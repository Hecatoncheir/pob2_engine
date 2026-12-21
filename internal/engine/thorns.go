package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Шипы наносят самостоятельное попадание. Множитель атаки, меткость,
// базовый критический шанс оружия и прибавки к чарам здесь не действуют.
type thornHit struct {
	stats         map[string]float64
	ignore, leech float64
}

func (c clientScenario) thornDamage() *thornHit {
	base := c.input("baseThorns") + c.base("BodyBaseArmour")*c.chance("BodyArmourThorns")
	base += c.s["Life"] * c.chance("ThornsPerLife")
	if base <= 0 && !hasThornRange(c.mods) {
		return nil
	}
	crit := min(100, c.apply("ThornsCritChance", 0))
	bonus := c.apply("ThornsCritBonus", clientmeta.CritBonus())
	s := map[string]float64{"CritChance": crit, "CritBonus": bonus}
	for _, kind := range damageElements {
		scope := native.HitScope("thorns", strings.ToLower(kind))
		raw := c.mods.Resolve("ThornsBase", scope).Base
		if kind == "Physical" {
			raw += base
		}
		amount := c.mods.Resolve("ThornsDamage", scope)
		hit := c.mods.Resolve("Damage", scope)
		amount.Increased += hit.Increased
		amount.MoreFactor *= hit.MoreFactor
		s[kind+"Average"] = max(0, amount.Apply(raw, modifier.Exact)) * (1 + crit*bonus/10000)
	}
	return &thornHit{stats: s, ignore: c.chance("ThornsIgnoreArmourChance"), leech: c.chance("ThornsLifeLeech")}
}

func hasThornRange(mods modifier.List) bool {
	for _, m := range mods {
		if strings.HasPrefix(m.Stat, "ThornsBase.") {
			return true
		}
	}
	return false
}

func (t *thornHit) parts(target native.Target) native.HitParts {
	d := native.SkillDamage{Stats: t.stats, Target: singleTarget(target)}
	normal := d.DirectParts()
	if t.ignore == 0 || target.Armour <= 0 {
		return normal
	}
	d.Target.Armour = 0
	var result native.HitParts
	result.AddScaled(normal, 1-t.ignore)
	result.AddScaled(d.DirectParts(), t.ignore)
	return result
}

func (c clientScenario) thorns() {
	t := c.thornDamage()
	if t == nil {
		return
	}
	armour, ok := c.s["EnemyArmour"]
	if !ok {
		armour = c.input("enemyArmour")
	}
	target := native.Target{Armour: max(0, armour-c.s["CurseArmourReduction"]), Resist: map[string]float64{}}
	if c.m.Config["enemyPhysicalReduction"].Value != "" {
		target.Resist["Physical"] = c.input("enemyPhysicalReduction")
	}
	for _, kind := range damageElements[1:] {
		target.Resist[kind] = configured(c.m, "enemy"+kind+"Resist", 0)
	}
	c.s["ThornsHit"] = t.parts(target).Total()
	c.s["ThornsLifeLeech"] = c.s["ThornsHit"] * t.leech
}

type barbSequences []*barbSequence

type barbSequence struct {
	name                                                           string
	cooldown, ready                                                float64
	hit                                                            *thornHit
	limit, repeats, remaining, received, interval, scheduled, hits float64
	landed                                                         remainder
	damage, bonus                                                  native.HitParts
}

func (p *rotationPlan) prepareBarbs(m build.Model, r *calculation.Result) {
	if m.Config["incomingMelee"].Value != "true" {
		return
	}
	for _, g := range p.groups {
		twice := g.bonus("DoubleBarbsHits")
		limit := max(twice, g.bonus("BarbsHits"))
		quill := g.bonus("QuillHits")
		if limit+quill <= 0 {
			continue
		}
		hit := (clientScenario{m: m, mods: r.Modifiers}).thornDamage()
		if hit == nil {
			assumption(r, "support.barbs", "Без базового урона шипов эта поддержка не добавляет урон.")
			return
		}
		b := p.fight.barbSequence(m, r, hit)
		g.barbs = b.sequences(g, limit, twice, quill)
	}
}

func (b barbSequence) sequences(g *damageGroup, limit, twice, quill float64) barbSequences {
	var result barbSequences
	if limit > 0 {
		v := b
		v.name = "Barbs"
		v.limit = limit
		if twice > 0 {
			v.repeats = 2
		}
		result = append(result, &v)
	}
	if quill > 0 {
		v := b
		v.name = "QuillBurst"
		v.limit = quill
		rate := g.damage.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
		v.cooldown = g.bonus("QuillBaseMS") / 1000 / max(rate, 0.0001)
		result = append(result, &v)
	}
	return result
}

func (f *fight) barbSequence(m build.Model, r *calculation.Result, hit *thornHit) barbSequence {
	b := barbSequence{hit: hit, repeats: 1}
	if m.Config["incomingHits"].Value != "" {
		b.scheduled = math.Floor(configured(m, "incomingHits", 0))
		b.interval = f.seconds / (b.scheduled + 1)
		assumption(r, "support.barbs.hits", "Указанные попадания ближнего боя распределены равномерно между началом и концом боя. Новый ответ шипами обновляет число усиленных ударов.")
	}
	return b
}

func (b *barbSequence) charges(f *fight, hits float64) float64 {
	received := 0.
	if b.interval > 0 {
		received = min(b.scheduled, math.Floor((f.now+timeEpsilon)/b.interval))
	} else if f.defence != nil {
		received = float64(f.defence.hits)
	}
	if received > b.received {
		b.remaining, b.received = b.limit, received
		b.landed = 0
	}
	if b.remaining <= 0 || f.now+timeEpsilon < b.ready {
		return 0
	}
	count := min(b.remaining, b.landed.take(hits))
	if b.cooldown > 0 && count > 0 {
		count = 1
		b.ready = f.now + b.cooldown
	}
	b.remaining -= count
	return count * b.repeats
}

func (f *fight) barbedHit(g *damageGroup) {
	for _, b := range g.barbs {
		b.strike(f, g)
	}
}

func (b *barbSequence) strike(f *fight, g *damageGroup) {
	if b.hit == nil {
		return
	}
	n := b.charges(f, g.damage.ExpectedHits())
	if n == 0 {
		return
	}
	b.hits += n
	target := g.damage.Target
	parts := b.hit.parts(target)
	b.damage.AddScaled(parts, n)
	for k, damage := range parts.ByType {
		b.bonus.Add(k, n*damage*target.BreakTakenPct(k)/100)
	}
	amount := parts.Total() * b.hit.leech * g.life.Amount * (1 - f.resistance/100)
	if amount <= 0 {
		return
	}
	for range int(n) {
		f.life.addLeech(f.now, amount, g.life)
	}
}

func (list barbSequences) contribute(p *native.Contribution, seconds float64) {
	if seconds <= 0 {
		return
	}
	for _, b := range list {
		p.Parts.AddScaled(b.damage, 1/seconds)
		p.Hits += b.damage.Total() / seconds
		p.BreakBonus += b.bonus.Total() / seconds
	}
}

func (list barbSequences) report(s map[string]float64, prefix string) {
	for _, b := range list {
		key := prefix + b.name
		s[key+"Hits"] = b.hits
		s[key+"Damage"] = b.damage.Total() + b.bonus.Total()
		s[key+"Remaining"] = b.remaining
		if b.cooldown > 0 {
			s[key+"Cooldown"] = b.cooldown
		}
	}
}

// Проверяем действие поддержки и все параметры запуска из одного снимка.
func supportedLink(c clientmeta.Chain) bool {
	if c.Root.ID == overchannelAction {
		return overchannelLink(c)
	}
	if crystalSupport(c) {
		return true
	}
	if c.Root.ID == eruptionSupport {
		return len(c.Linked) == 1 && c.Linked[0].ID == "TriggeredBladePillarOnHitPlayer" && len(c.Linked[0].Parts) == 2
	}
	if c.Root.ID == hardyTotems {
		return hardyLink(c) && len(c.Root.Parts) == 1 && c.Root.Parts[0].Stats["support_hardy_totems_trigger_splinter_explosion_on_death_chance_%"] == 100
	}
	if c.Root.ID != "SupportQuillburstPlayer" {
		return len(c.Linked) == 0
	}
	if len(c.Linked) != 1 {
		return false
	}
	a := c.Linked[0]
	if a.ID != "TriggeredQuillburstPlayer" || len(a.Parts) != 1 {
		return false
	}
	p := a.Parts[0]
	cd := a.Cooldown[1]
	return p.Has("display_skill_deals_thorns_damage") && p.Stats["triggered_by_spiked_gauntlets_support_%"] == 100 && cd[0] == 1 && cd[1] > 0
}

func (a supportAction) quill(child clientmeta.Action) {
	flat("QuillBaseMS")(a, float64(child.Cooldown[1][1]))
	radius := child.Parts[0].Stats["active_skill_base_area_of_effect_radius"]
	a.r.Stats["QuillBurstRadiusMetres"] = radius / 10 * math.Sqrt(max(0, a.r.Modifiers.Resolve("SkillArea", nil).Apply(1, modifier.Exact)))
}
