package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const darkEffigy = "Metadata/Items/Gem/SkillGemDarkEffigy"
const flameEffigy = "Metadata/Items/Gem/SkillGemFlameEffigy"

// Установка и сотворение снаряда занимают по 1000 мс до модификаторов.
// GrantedEffects клиента 27398086, поле 76 у обоих действий каждой пары.
func addEffigy(m build.Model, r *calculation.Result, g build.Gem, source string) string {
	c := clientmeta.Actions(g.ID)[0]
	root, hit := c.Root.Parts[0], c.Linked[0].Parts[0]
	kind := "chaos"
	targets := configured(m, "effigyChaosDebuffs", 0)
	if g.ID == flameEffigy {
		kind = "fire"
		targets = 0
		if m.Config["enemyIgnited"].Value == "true" {
			targets = 1
		}
	}
	low := hit.Value(g.Level, "spell_minimum_base_"+kind+"_damage")
	high := hit.Value(g.Level, "spell_maximum_base_"+kind+"_damage")
	if low <= 0 || high < low {
		warn(r, source, "Нет диапазона урона снаряда тотема на выбранном уровне.")
		return ""
	}
	s := r.Stats
	s["TotemPlacementSeconds"] = 1 / r.Modifiers.Resolve("SupportedPlacementSpeed", nil).Apply(1, modifier.Exact)
	s["TotemActiveSeconds"] = r.Modifiers.Resolve("SkillDuration", nil).Apply(root.Stats["base_totem_duration"]/1000, modifier.Exact)
	s["TotemRangeMetres"] = root.Stats["base_totem_range"] / 10
	s["TotemBlastRadiusMetres"] = (hit.Stats["active_skill_base_secondary_area_of_effect_radius"] + c.Linked[0].QualityBonus(g.Quality, "active_skill_base_secondary_area_of_effect_radius")) / 10
	if configured(m, "totemTargetDistance", configured(m, "enemyDistance", 0)) > s["TotemRangeMetres"] {
		targets = 0
	}
	s["TotemProjectilesPerVolley"] = targets
	if targets == 0 {
		diagnostic(r, "info", source, "Для залпов цель должна быть в радиусе тотема и иметь соответствующий эффект постепенного урона хаосом или поджог.")
	}
	r.Modifiers.Add("AreaSpell", modifier.Base, 1, source)
	r.Modifiers.Add("Seconds", modifier.Base, 1, source)
	r.Modifiers.Add("Speed.spell", modifier.Increase, r.Modifiers.Resolve("SupportedTotemCast", nil).Increased, source)
	s["CastSeconds"] = 1
	addCritical(r, hit.Critical[g.Level]/100, source)
	assumption(r, source, "По умолчанию тотем устанавливается рядом с героем. После окончания действия ставится новый. Цель остаётся под заданными эффектами и в зоне попадания снарядов.")
	return addGemDamage(r, []any{kind, low, high}, source)
}

type effigyPlan struct {
	interval, bonus, cap, area, damage float64
	actions, splits                    int
}

func (g *damageGroup) prepareEffigy() {
	s := g.damage.Stats
	if s["TotemPlacementSeconds"] <= 0 {
		return
	}
	e := g.totemPlan(1 / s["Speed"])
	g.pulses = &pulsePlan{duration: s["TotemActiveSeconds"], delay: e.interval, interval: e.interval, limit: 1, effigy: e}
}

func (g *damageGroup) totemPlan(interval float64) *effigyPlan {
	return &effigyPlan{interval: interval,
		bonus: g.bonus("TotemSpeedPerSecond"), cap: g.bonus("TotemSpeedCap"),
		area: g.bonus("TotemSplitArea"), damage: g.bonus("TotemSplitDamage"),
		actions: int(g.bonus("TotemSplitAfter")), splits: int(g.bonus("TotemSplits"))}
}

func (e *effigyPlan) speed(elapsed float64) float64 {
	age := math.Floor(elapsed + timeEpsilon)
	return 1 + min(e.cap, e.bonus*age)/100
}

func (e *effigyPlan) stage(volley int) int {
	return min(e.splits, volley/max(1, e.actions))
}

func (p *pulseStream) nextVolley(e *effigyPlan) {
	p.at += e.interval / e.speed(p.at-p.start)
	p.volley++
}

func (f *fight) volley(p pulseStream, e *effigyPlan) {
	g := p.group
	s := g.damage.Stats
	stage := e.stage(p.volley)
	count := (1 << stage) * int(s["TotemProjectilesPerVolley"])
	factor := p.factor * math.Pow(1+e.damage/100, float64(stage))
	s["TotemFinalAreaPct"] = (100 + s["TotemAreaIncreasePct"]) * math.Pow(1+e.area/100, float64(stage))
	s["TotemVolleys"]++
	for range count {
		if f.steps >= eventLimit {
			return
		}
		f.steps++
		f.strikeOnce(g, factor)
	}
}
