package engine

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type followup struct {
	normal, charged, burst  *damageGroup
	delay, extra, retain    float64
	limit, pending, skipped int
}

type scheduledAttack struct {
	event           func(*fight)
	returning       bool
	lastSpirit      float64
	spear           *fieldSpear
	batStorm        *batStorm
	rune            *conductiveRune
	cryEcho         int
	iceFragment     bool
	orderMultiplier float64
	order           *minionOrder
	anvil           bool
	falling         bool
	core            bool
	rain            bool
	owner, hit      *damageGroup
	at, factor      float64
	disk, siege     bool
}

// У дочернего попадания собственные конверсия, броня цели и состояния.
// Цена применения и счётчик использований остаются у исходной атаки.
func (g *damageGroup) areaFollowup(p clientmeta.Part) *damageGroup {
	a := g.series
	d := g.damage
	d.Mods = slices.DeleteFunc(slices.Clone(d.Mods), func(x modifier.Modifier) bool {
		return x.Source == bloodHuntSkewer || x.Stat == "Damage.attack" && strings.HasSuffix(x.Source, "."+a.id)
	})
	for key, stat := range map[string]string{
		"active_skill_shock_chance_+%_final":           "ShockChance",
		"active_skill_shock_as_though_damage_+%_final": "ShockAsDamage",
		"active_skill_ignite_effect_+%_final":          "IgniteMagnitude",
	} {
		if v := p.Value(a.level, key); v != 0 {
			d.Mods.Add(stat, modifier.More, v, p.ID)
		}
	}
	// Вторая часть содержит дополнительную долю от исходного физического урона.
	p.Stats = maps.Clone(p.Stats)
	if p.Stats == nil {
		p.Stats = map[string]float64{}
	}
	for _, element := range []string{"lightning", "cold", "fire"} {
		key := "active_skill_base_physical_damage_%_to_convert_to_" + element
		p.Stats[key] = min(100, p.Stats[key]+a.part.Stats[key])
	}
	raw := (linkedHit{}).ranges(d, p)
	s := maps.Clone(d.Stats)
	d.Stats = s
	d.Target.HitsPerUse = 1
	mult := rules.Number("linked_factor", p.Damage[a.level], s["CritChance"], s["CritBonus"])
	s["AverageDamage"] = 0
	for _, name := range damageElements {
		scope := native.HitScope("melee", strings.ToLower(name))
		scope["attackArea"], scope["area"] = true, true
		if !clientmeta.HasTag(g.id, "Melee") {
			scope["melee"], scope["meleePhysical"] = false, false
		}
		hit := max(0, d.Mods.Resolve("Damage", scope).Apply(raw[name], modifier.Exact)) * mult
		s[name+"Average"] = hit
		s["AverageDamage"] += hit
	}
	s["HitDPS"] = s["AverageDamage"] * s["HitChance"] / 100
	return &damageGroup{index: g.index, id: g.id, damage: d}
}

func (a *attackSeries) setupFollowup(g *damageGroup, r *calculation.Result, gem build.Gem, action clientmeta.Action) {
	switch a.id {
	case "EarthquakePlayer", "StormcallerArrowPlayer", "ExplosiveSpearPlayer", "EngagePlayer", "DisengagePlayer", "FangsOfFrostPlayer":
	default:
		return
	}
	if a.other.Damage[a.level] <= 0 {
		warn(r, "attack.followup", "Для второй части атаки нет урона на этом уровне.")
		return
	}
	v := func(k string) float64 { return a.part.Value(a.level, k) + action.QualityBonus(gem.Quality, k) }
	b := &followup{normal: g.areaFollowup(a.other), delay: v("base_skill_detonation_time") / 1000}
	a.follow = b
	switch a.id {
	case "EarthquakePlayer":
		b.limit = int(v("base_number_of_earthquakes_allowed"))
		assumption(r, "attack.ground", "Цель остаётся на вздыбленной земле. При достижении лимита участков новый удар не создаёт волну.")
	case "StormcallerArrowPlayer":
		b.delay = max(0, g.damage.Mods.Resolve("SkillDuration", nil).Apply(v("base_skill_effect_duration")/1000, modifier.Exact))
		assumption(r, "attack.bolt", "Цель остаётся у стрелы до удара молнии. Шок от молнии считается отдельно от попадания стрелы.")
	case "ExplosiveSpearPlayer":
		b.limit = int(v("base_number_of_remote_spear_mines_allowed"))
		if len(action.Parts) < 3 || action.Parts[2].Damage[a.level] <= 0 {
			warn(r, "attack.spear", "Для усиленного взрыва нет данных этого уровня.")
			return
		}
		b.charged = g.areaFollowup(action.Parts[2])
		assumption(r, "attack.spear", "Цель находится рядом с копьями. Учтены запал, детонатор и немедленный усиленный взрыв при затрате заряда ярости.")
	default:
		b.extra = v("disengage_%_chance_for_additional_shockwave") / 100
		b.retain = v("chance_to_not_consume_parried_%") / 100
		assumption(r, "attack.parry", "Парирование задаётся на начало боя. Следующие попадания учитывают вероятность сохранения эффекта после удара.")
	}
}

func (f *fight) scheduleAttack(g *damageGroup, factor float64) {
	a := g.series
	b := a.follow
	switch a.id {
	case "EngagePlayer", "DisengagePlayer", "FangsOfFrostPlayer":
		f.parriedFollowup(g, factor)
		return
	case "ExplosiveSpearPlayer":
		if b.charged != nil && f.chargeSpear(g) {
			f.followupHit(g, b.charged, factor)
			return
		}
	}
	if b.delay <= 0 {
		f.followupHit(g, b.normal, factor)
		return
	}
	if b.limit > 0 && b.pending >= b.limit {
		b.skipped++
		return
	}
	b.pending++
	f.queueAttack(scheduledAttack{owner: g, hit: b.normal, at: f.now + b.delay, factor: factor})
}

func (f *fight) queueAttack(event scheduledAttack) {
	index := len(f.attacks)
	for index > 0 && f.attacks[index-1].at > event.at {
		index--
	}
	f.attacks = slices.Insert(f.attacks, index, event)
}

func (f *fight) parriedFollowup(g *damageGroup, factor float64) {
	a := g.series
	b := a.follow
	chance := min(1, g.damage.ExpectedHits())
	if chance <= 0 || f.parriedChance <= 0 {
		return
	}
	proc := f.parriedChance * chance
	f.consumedParry(g, proc*(1-b.retain))
	f.parriedChance = max(0, f.parriedChance-proc*(1-b.retain))
	f.charges.grant(f.now, g, frenzy, proc*a.part.Value(a.level, "consume_parry_debuff_on_hit_to_gain_X_frenzy_charges"))
	if proc < 1e-8 {
		return
	}
	f.followupHit(g, b.normal, factor*proc*(1+b.extra))
	a.secondaryHits += proc*(1+b.extra) - 1
	if a.id == "FangsOfFrostPlayer" {
		f.hazards.chilled = true
	}
}

func (f *fight) followupHit(g, hit *damageGroup, factor float64) {
	if factor <= 0 {
		return
	}
	g.series.secondaryHits++
	f.extraStrike(hit, factor)
}

func (e scheduledAttack) due(now float64, detonate bool) bool {
	return e.at <= now+timeEpsilon || detonate && e.owner != nil && e.owner.series.id == "ExplosiveSpearPlayer"
}
func (f *fight) releaseAttacks(detonate bool) {
	// Попадание само может поставить в очередь отложенное действие поддержки.
	// Убираем текущее событие до вызова, чтобы сохранить новые записи.
	for i := 0; i < len(f.attacks); {
		e := f.attacks[i]
		if !e.due(f.now, detonate) {
			if !detonate {
				break
			}
			i++
			continue
		}
		if i == 0 {
			f.attacks = f.attacks[1:]
		} else {
			f.attacks = slices.Delete(f.attacks, i, i+1)
		}

		f.resolveAttack(e)
	}
}
func (f *fight) resolveAttack(e scheduledAttack) {
	if e.event != nil {
		e.event(f)
		return
	}
	if e.returning {
		f.returnHit(e)
		return
	}
	if e.spear != nil {
		e.spear.trigger(f, e)
		return
	}
	if e.rune != nil {
		e.rune.activate(f)
		return
	}
	if e.cryEcho > 0 {
		f.repeatCry(e.hit, e.cryEcho)
		return
	}
	if e.order != nil {
		f.resolveOrder(e.order)
		return
	}
	f.resolveOrdinaryAttack(e)
}

func (f *fight) resolveOrdinaryAttack(e scheduledAttack) {
	if e.batStorm != nil {
		if e.at <= e.batStorm.end+timeEpsilon {
			f.extraStrike(e.hit, e.factor)
		}
		return
	}
	if e.anvil {
		f.dropAnvil(e)
		return
	}
	if e.falling {
		f.fallingHit(e.hit, e.factor)
		return
	}
	if e.core {
		f.gems.add("VolatileExplosions", 1)
	}
	if e.rain {
		f.gems.add("RainArrowsLanded", 1)
	}
	if e.hit.actor != nil {
		f.resolveActorHit(e)
		return
	}
	if e.siege {
		e.factor *= f.siegeFactor(e.hit)
	}
	if e.disk && e.hit.drill != nil {
		f.miniDisk(e.hit, e.factor)
		return
	}
	if e.disk {
		f.diskHit(e.hit, e.factor)
		return
	}
	if e.owner == nil {
		f.extraStrike(e.hit, e.factor)
		return
	}
	e.owner.series.follow.pending--
	f.followupHit(e.owner, e.hit, e.factor)
}

func (p *rotationPlan) finishFollowups(r *calculation.Result) {
	for _, g := range p.manual {
		if g.series == nil || g.series.follow == nil {
			continue
		}
		b := g.series.follow
		prefix := fmt.Sprintf("Group%d", g.index)
		r.Stats[prefix+"PendingHits"] = float64(b.pending)
		r.Stats[prefix+"SkippedGrounds"] = float64(b.skipped)
		for _, hit := range []*damageGroup{b.normal, b.charged, b.burst} {
			if hit == nil || hit.strikes == 0 {
				continue
			}
			hit.rate = hit.strikes / p.fight.seconds
			p.groups = append(p.groups, hit)
		}
	}
}

func jumpSpeed(s map[string]float64, minimum float64) {
	if minimum <= 0 {
		return
	}
	s["Speed"] = math.Min(s["Speed"], 1000/minimum)
	s["UsesPerSecond"] = math.Min(s["UsesPerSecond"], s["Speed"])
	s["HitDPSBeforeAccuracy"] = s["AverageDamage"] * s["UsesPerSecond"]
	s["HitDPS"] = s["HitDPSBeforeAccuracy"] * s["HitChance"] / 100
}

func (a *attackSeries) spear(f *fight, g *damageGroup, factor float64) {
	n := 0
	if f.chargeSpear(g) {
		n = int(a.part.Stats["lightning_spear_additional_number_to_split_when_charged"])
	}
	others := min(n, a.nearby)
	if others > 0 {
		d := g.damage.Scaled(factor)
		d.Target.HitsPerUse = 1
		chance := d.Stats["HitChance"] / 100
		a.secondaryDamage += d.Calculate(float64(others)*chance, nil).Hits
		a.secondaryHits += float64(others) * chance * chance
	}
	a.spread = min(a.nearby-others, (1+others)*int(g.damage.Stats["SpearShards"]))
	if a.spread > 0 {
		a.projectile(g, factor)
	}
}

func (f *fight) resolveActorHit(e scheduledAttack) {
	if e.lastSpirit > 0 && f.gems.raging != nil {
		// В одной очереди могут быть удары сразу двух духов. При замене
		// самого старого отменяем только его долю ещё не нанесённого удара.
		v := f.gems.raging
		e.factor = max(0, min(e.factor, e.lastSpirit-(v.summoned-float64(v.limit))))
	}
	f.actorStrike(e.hit, e.factor)
	if e.orderMultiplier > 0 {
		e.hit.weight += e.factor * (e.orderMultiplier - 1)
	}
}
