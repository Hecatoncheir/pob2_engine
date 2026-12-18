package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
)

const battershout = "SupportBattershoutPlayer"

type cryEffects struct {
	echo                                   *cryEcho
	base, perCost, perRecent, unique, paid float64
	recent                                 []float64
}

func (a supportAction) corruptingCry(parent, support build.Gem) bool {
	chain := clientmeta.Actions(support.ID)
	if len(chain) != 1 || len(chain[0].Linked) != 1 || len(chain[0].Root.Parts) != 1 {
		return false
	}
	root := chain[0].Root.Parts[0]
	if !root.Has("warcry_triggers_corrupting_cry") && !root.Has("warcry_triggers_paquates_pact") {
		return false
	}
	if len(chain[0].Linked[0].Parts) != 1 {
		return false
	}
	part := chain[0].Linked[0].Parts[0]
	level := int(a.r.Stats["EffectiveGemLevel"])
	if level == 0 {
		level = parent.Level
	}
	base := part.Value(level, "skill_corrupted_blood_amount_to_apply")
	if base <= 0 || !part.Has("corrupted_blood_is_multiplied_by_monster_power") {
		return false
	}
	flat("CryBloodBase")(a, base)
	flat("CryBloodUnique")(a, part.Value(level, "support_corrupting_cry_corrupted_blood_inflicted_on_uniques_+%_final"))
	flat("CryBloodCostBonus")(a, part.Value(level, "support_corrupting_cry_apply_corrupted_blood_+%_final_permyriad_per_10_upfront_life_cost_of_triggering_skill"))
	flat("CryBloodRecent")(a, root.Stats["support_corrupting_cry_%_life_cost_per_supported_skill_trigger_or_use_recently_up_to_30%"])
	if area := root.Stats["support_corrupting_cry_area_of_effect_+%_final"]; area != 0 {
		more("SkillArea")(a, area)
	}
	assumption(a.r, a.source, "Цель находится в области клича. Запас крови зависит от мощи одной цели. Урон самого клича предшествует наложению крови. Дополнительная потеря здоровья показана отдельно от урона.")
	return true
}

func (c *cryEffects) setup(g *damageGroup) {
	c.base = g.bonus("CryBloodBase")
	if c.base == 0 {
		return
	}
	c.perCost = g.bonus("CryBloodCostBonus")
	c.perRecent = g.bonus("CryBloodRecent")
	c.unique = g.bonus("CryBloodUnique")
}

// Учитываются предыдущие оплаченные применения за четыре секунды.
// Неудачная попытка не повышает цену следующей.
func (c *cryEffects) surcharge(at, maximum float64) float64 {
	if c.perRecent == 0 {
		return 0
	}
	for len(c.recent) > 0 && c.recent[0]+4 <= at+timeEpsilon {
		c.recent = c.recent[1:]
	}
	return math.Floor(maximum * min(30, c.perRecent*float64(len(c.recent))) / 100)
}

func (c *cryEffects) pay(at, life float64) {
	if c.base == 0 {
		return
	}
	c.paid = life
	if c.perRecent > 0 {
		c.recent = append(c.recent, at)
	}
}

func (f *fight) completeCry(g *damageGroup, repeat int) {
	if repeat == 0 {
		f.finishCry(g)
		f.queueCryEchoes(g)
	}
}

func (f *fight) finishCry(g *damageGroup) {
	c := &g.support.cry
	if c.base == 0 {
		return
	}
	amount := c.base * g.cryPower(f.charges.enemyPower)
	if f.gains.unique {
		amount *= 1 + c.unique/100
	}
	amount *= 1 + math.Floor(c.paid/10)*c.perCost/10000
	t := &f.gems
	if t.bloodCap > 0 {
		amount = min(amount, max(0, t.bloodCap-t.blood))
	}
	t.blood += amount
	t.add("CorruptingCryBlood", amount)
	t.add("CorruptingCryTriggers", 1)
	t.add("CorruptingCryLifePaid", c.paid)
}

func (v *gemTrigger) startBattershout(g *damageGroup, a clientmeta.Action, level int) bool {
	v.part, v.level = a.Parts[0], level
	if v.part.Critical[level] == 0 {
		v.part.Critical = map[int]float64{level: v.value("additional_base_critical_strike_chance")}
		a.Parts = []clientmeta.Part{v.part}
	}
	base := v.batterBase()
	if base <= 0 {
		return false
	}
	v.hit = triggeredPart(g, a, level, "Physical", base)
	v.hit.weightedAverage = true
	g.children = append(g.children, v.hit)
	return true
}

func (f *fight) breakCry(g *damageGroup) {
	if f.armour == nil || g.bonus("BreakCry") == 0 {
		return
	}
	for _, v := range g.events {
		if v.id == battershout {
			f.detonateBreak(v)
		}
	}
}

func (f *fight) detonateBreak(v *gemTrigger) {
	a := f.armour
	a.advance(f.now)
	if !a.broken {
		return
	}
	broken := a.base - a.left
	a.consumed++
	f.scavengeShards()
	a.restore()
	a.record(f.now)
	factor := 1 + broken*v.value("support_battershout_physical_damage_equal_to_%_of_broken_armour")/(100*v.batterBase())
	if f.gains.unique {
		factor *= 1 + v.value("active_skill_damage_+%_final_vs_unique_enemies")/100
	}
	v.hit.casts++
	f.gems.add("BattershoutArmourConsumed", broken)
	f.extraStrike(v.hit.hit, factor)
}

func (v *gemTrigger) batterBase() float64 {
	return (v.value("secondary_minimum_base_physical_damage") + v.value("secondary_maximum_base_physical_damage")) / 2
}
