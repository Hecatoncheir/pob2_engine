package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Оглушения приходятся только на время, когда герой занят умением.
// Дистанции отбрасывания даны в единицах свойства base_knockback_distance.
func (a supportAction) windWave(c clientmeta.Chain) bool {
	if len(c.Linked) != 1 || c.Linked[0].ID != "KnockbackWavePlayer" || len(c.Linked[0].Parts) != 1 {
		return false
	}
	p := c.Linked[0].Parts[0]
	if !p.Has("base_deal_no_damage") || !p.Has("trigger_on_stunned_while_performing_supported_skill") {
		return false
	}
	s := p.Stats
	flat("WindWaveRate")(a, a.input("playerStunsPerSecond"))
	flat("WindWaveRadius")(a, s["active_skill_base_area_of_effect_radius"]/10)
	flat("WindWaveTarget")(a, configured(a.m, "enemyDistance", 2))
	flat("WindWaveSpeed")(a, s["base_knockback_speed_+%"])
	x := min(1, configured(a.m, "enemyDistance", 2)*10/max(1, s["generic_knockback_distance_limit"]))
	near, far := s["generic_knockback_+%_final_at_min_distance"], s["generic_knockback_+%_final_at_max_distance"]
	flat("WindWaveDistance")(a, s["base_knockback_distance"]*(1+((1-x)*near+x*far)/100))
	assumption(a.r, a.source, "Оглушения равномерно распределены по времени применения умения. Волна отбрасывает без урона. Перемещение противника после волны и прерывание применения не моделируются.")
	return true
}

func (f *fight) windWave(g *damageGroup) {
	radius := g.bonus("WindWaveRadius")
	if radius <= 0 || g.automatic || g.minion {
		return
	}
	radius *= math.Sqrt(max(0, g.damage.Mods.Resolve("SkillArea", nil).Apply(1, modifier.Exact)))
	f.gems.stats["WindWaveRadius"] = radius
	seconds := max(0, min(f.seconds-f.now, g.attackTime()))
	n := g.support.waveStuns.take(seconds * g.bonus("WindWaveRate"))
	if n <= 0 {
		return
	}
	f.gems.add("WindWaveTriggers", n)
	if g.bonus("WindWaveTarget") > radius+timeEpsilon {
		return
	}
	d := g.damage.Mods.Resolve("KnockbackDistance", nil).Apply(g.bonus("WindWaveDistance"), modifier.Exact)
	f.gems.add("WindWaveKnockbacks", n)
	f.gems.add("WindWaveKnockbackDistance", n*d)
	f.gems.stats["WindWaveKnockbackSpeedPct"] = g.bonus("WindWaveSpeed")
}
