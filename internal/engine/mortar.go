package engine

import (
	"context"
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"slices"
)

const mortarID = "Metadata/Items/Gem/SkillGemMortarCannon"
const mortarArea = "totem_skill_area_of_effect_+%"

type mortarState struct {
	plan       *effigyPlan
	start      float64
	volleys    int
	cursor     int
	firing     *damageGroup
	outOfRange bool
}

func (p *rotationPlan) planMortar(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, g *damageGroup) error {
	group := m.Groups[g.index-1]
	q := g.socketSequence(group.Gems[0])
	a := &actionSeries{kind: "mortar", sequence: q, owner: g, mortar: &mortarState{plan: g.totemPlan(0)}}
	m.Groups = slices.Clone(m.Groups)
	for _, gem := range group.Gems[1:] {
		if _, ok := clientmeta.Grenade(gem.ID); !ok || !gem.Enabled {
			continue
		}
		m.Groups[g.index-1].Gems = mortarGems(gem, group.Gems[1:])
		if err := a.addGrenade(ctx, c, m, r); err != nil {
			return err
		}
	}
	source := fmt.Sprintf("gem.%d.mortar", g.index)
	if len(a.hits) == 0 {
		missing(r, source, "Для мортиры нужен арбалет и хотя бы одна включённая граната с известным запалом.")
		return nil
	}
	a.prepareMortar(m)
	assumption(r, source, "Одна мортира выбирает готовые гранаты по кругу. К перезарядке установки добавляется базовая перезарядка вложенных гранат. Герой оплачивает установку, сниженная стоимость гранаты показана отдельно. У каждой свой запас выстрелов и запал.")
	p.registerSequence(g, a, r)
	return nil
}

// Установка, жизнь и длительность относятся к баллисте. Только совместимые
// с самой гранатой поддержки проходят повторную проверку в её группе.
func mortarGems(gem build.Gem, others []build.Gem) []build.Gem {
	out := []build.Gem{gem}
	for _, v := range others {
		if rule, ok := clientmeta.SupportFor(v.ID); v.Enabled && ok && rule.Matches(gem.ID) {
			out = append(out, v)
		}
	}
	return out
}

func (a *actionSeries) addGrenade(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result) error {
	index := a.owner.index
	// Множители баллисты применяются к границам урона каждого типа до округления.
	m.MainGroup = index
	initial := calculation.Result{Stats: map[string]float64{}}
	initial.Modifiers.Add("Damage.attack", modifier.More, a.child("support_grenade_ballista_damage_+%_final"), "mortar.damage")
	initial.Modifiers.Add("Damage.attack", modifier.More, a.owner.damage.Stats["TotemDamageMorePct"], "mortar.totem")
	skill, err := c.evaluateSkill(ctx, m, initial)
	if err != nil {
		return err
	}
	appendSkillIssues(r, skill, index)
	h := damageGroup{id: m.Groups[index-1].Gems[0].ID, index: index}
	h.damage.Stats = skill.Stats
	h.damage.Mods = skill.Modifiers
	h.damage.Target = a.owner.damage.Target
	m.MainGroup = 0
	h, ok, err := c.prepareDamageGroup(m, r, h.damage.Target, index, skill, h)
	if err != nil {
		return err
	}
	if !ok || h.grenade == nil || !a.mortarShot(&h) {
		warn(r, fmt.Sprintf("gem.%d.mortar", index), "Для гранаты не удалось рассчитать атаку из арбалета, время запала или восстановление применений.")
		return nil
	}
	if err := c.prepareCluster(ctx, m, &h); err != nil {
		return err
	}
	a.hits = append(a.hits, &h)
	return nil
}

func (a *actionSeries) mortarShot(g *damageGroup) bool {
	s, mods := g.damage.Stats, g.damage.Mods
	rate := mods.Resolve("CooldownRecovery", nil)
	rate.Increased += a.child(recoveryRate)
	speed := s["Speed"] * (1 + a.child("support_grenade_ballista_attack_speed_+%_final")/100)
	speed = mods.Resolve("TotemSpeed", nil).Apply(speed, modifier.Exact)
	speed = a.owner.damage.Mods.Resolve("SupportedTotemAttack", nil).Apply(speed, modifier.Exact)
	if speed <= 0 || s["BaseCooldown"] <= 0 || s["GrenadeFuseSeconds"] <= 0 || s["StoredUses"] <= 0 {
		return false
	}
	s["MortarInterval"] = max(.01, 1/speed)
	s["Cooldown"] = s["BaseCooldown"] / max(.01, rate.Apply(1, modifier.Exact))
	s["MortarRadius"] = (s["BaseSkillRadius"] + s["QualityRadius"]) * areaScale(mods, a.root(mortarArea)+a.owner.damage.Stats["TotemAreaIncreasePct"], 0)
	return true
}

func (a *actionSeries) prepareMortar(m build.Model) {
	d := a.owner.damage
	s := d.Stats
	a.duration = effectSeconds(d.Mods, a.root(totemTime))
	a.impactOffset = configured(m, "chainImpactOffset", 0) * 10
	distance := configured(m, "totemTargetDistance", configured(m, "enemyDistance", 3))
	a.mortar.outOfRange = distance*10 > a.root("base_totem_range")
	placement := a.Root.Timing(a.level).Cast
	if placement <= 0 {
		placement = configured(m, "baseTotemPlacement", 1)
	}
	speed := d.Mods.Resolve("TotemPlacementSpeed", nil).Apply(1, modifier.Exact)
	s["TotemPlacementSeconds"] = max(.05, placement/max(.01, d.Mods.Resolve("SupportedPlacementSpeed", nil).Apply(speed, modifier.Exact)))
	// MetaGemStatDescriptions явно прибавляет перезарядку. Скидка на
	// вложенное умение относится к гранате, а не к установке баллисты.
	var extra float64
	for _, h := range a.hits {
		shot := h.damage.Stats
		shot["MortarShotCost"] = math.Floor(shot["ManaCost"] * (1 + a.child("meta_totem_support_mana_cost_+%_final")/100))
		extra += shot["BaseCooldown"]
	}
	s["Speed"] = 1 / s["TotemPlacementSeconds"]
	s["BaseCooldown"] += extra
	s["Cooldown"] = s["BaseCooldown"] / max(.01, effectRecovery(d.Mods, a.Root, a.quality, nil))
}

func (a *actionSeries) deployMortar(f *fight) {
	a.expires = f.now + f.totemDuration(a.owner, a.duration)
	a.owner.ready = max(a.owner.ready, a.expires)
	a.next = 0
	a.mortar.firing = nil
	a.mortar.start = f.now
	a.mortar.volleys = 0
	if !a.mortar.outOfRange {
		a.aimMortar(f.now)
	}
}

// Перезарядка идёт и во время других выстрелов. Если запас исчерпан,
// следующее событие — готовность первой гранаты, затем сама атака.
func (a *actionSeries) aimMortar(now float64) {
	b := a.mortar
	b.firing = nil
	a.next = a.expires
	for i := range a.hits {
		j := (i + b.cursor) % len(a.hits)
		h := a.hits[j]
		s := h.damage.Stats
		h.grenade.refill(now, s)
		if h.grenade.stock <= 0 {
			a.next = min(a.next, h.grenade.next)
			continue
		}
		a.next = now + s["MortarInterval"]/b.plan.speed(now-b.start)
		if a.next <= a.expires+timeEpsilon {
			h.grenade.take(now, s)
			b.firing = h
			b.cursor = (j + 1) % len(a.hits)
		}
		break
	}
	if a.next > a.expires+timeEpsilon || b.firing == nil && a.next >= a.expires-timeEpsilon {
		a.next = 0
	}
}

func (a *actionSeries) mortarTick(f *fight) {
	if h := a.mortar.firing; h != nil {
		a.fireMortar(f, h)
	}
	a.aimMortar(f.now)
}

// Разделённые баллисты делают общий залп и делят запас применений.
// Каждая копия создаёт гранату со своим попаданием и уменьшенной областью.
func (a *actionSeries) fireMortar(f *fight, h *damageGroup) {
	b := a.mortar
	stage := b.plan.stage(b.volleys)
	b.volleys++
	s := h.damage.Stats
	radius := s["MortarRadius"] * math.Pow(1+b.plan.area/100, float64(stage)/2)
	factor := math.Pow(1+b.plan.damage/100, float64(stage))
	for range 1 << stage {
		if f.steps >= eventLimit {
			return
		}
		f.steps++
		h.uses++
		if a.impactOffset <= radius+timeEpsilon {
			f.launch(h, factor)
		}
	}
}

func (a *actionSeries) reportMortar(s map[string]float64, key string) {
	if a.mortar == nil {
		return
	}
	s[key+"MortarManaCost"] = a.owner.damage.Stats["ManaCost"]
	s[key+"MortarCooldown"] = a.owner.damage.Stats["Cooldown"]
	for i, h := range a.hits {
		prefix := fmt.Sprintf("%sMortar%d", key, i+1)
		s[prefix+"Shots"] = h.uses
		s[prefix+"ShotCost"] = h.damage.Stats["MortarShotCost"]
		s[prefix+"SteadyHitDPS"] = h.damage.DirectHits() / max(h.damage.Stats["MortarInterval"], h.damage.Stats["Cooldown"])
		s[prefix+"Explosions"] = h.strikes
		s[prefix+"Cooldown"] = h.damage.Stats["Cooldown"]
		s[prefix+"Radius"] = h.damage.Stats["MortarRadius"]
		s[prefix+"Interval"] = h.damage.Stats["MortarInterval"]
		s[prefix+"Fuse"] = h.damage.Stats["GrenadeFuseSeconds"]
	}
}
