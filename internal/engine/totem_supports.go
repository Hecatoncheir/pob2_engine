package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Время действия купели не зависит от того, может ли тотем сейчас стрелять.
func (f *fight) startFonts(g *damageGroup, duration float64) {
	s := g.damage.Stats
	distance := s["TotemDistance"]
	for _, font := range []struct {
		name   string
		window *buffWindow
	}{{"Blood", &f.gains.bloodFont}, {"Mana", &f.gains.manaFont}, {"Anger", &f.gains.angerFont}} {
		key := "FontOf" + font.name
		if distance <= s[key+"RadiusMetres"] {
			font.window.start(f.now, f.seconds, duration*1000, s[key+"Pct"])
		}
	}
}

func fontRadius(name string) supportOp {
	return func(a supportAction, v float64) {
		a.r.Stats["FontOf"+name+"RadiusMetres"] = v / 10
		a.r.Stats["TotemDistance"] = a.input("totemDistance")
		if name == "Blood" || name == "Mana" {
			assumption(a.r, a.source, "Похищение в купели рассчитано от физического урона попаданий героя в её радиусе. Попадания самого тотема не восстанавливают ресурсы героя.")
		}
	}
}

const splinterExplosion = "TriggeredSplinterExplosionHardyTotems"
const hardyTotems = "SupportHardyTotemsPlayerThree"

func hardyLink(c clientmeta.Chain) bool {
	if len(c.Linked) != 1 || c.Linked[0].ID != splinterExplosion || len(c.Linked[0].Parts) != 1 {
		return false
	}
	p := c.Linked[0].Parts[0]
	return p.Has("is_area_damage") && p.Stats["triggered_on_death_%"] == 100 && p.Stats["base_physical_damage_equal_to_%_of_totem_life"] > 0
}

func (a supportAction) hardyBlast(p clientmeta.Part) {
	s := a.r.Stats
	s["TotemDeathDamagePct"] = p.Stats["base_physical_damage_equal_to_%_of_totem_life"]
	s["TotemDeathRadius"] = p.Stats["active_skill_base_area_of_effect_radius"] / 10
	s["TotemDeathBaseCrit"] = p.Critical[1] / 100
	s["TotemDeathAfter"] = a.input("totemDeathAfter")
	s["TotemDeathDistance"] = configured(a.m, "totemTargetDistance", a.input("enemyDistance"))
	if s["TotemDeathAfter"] > 0 && a.input("baseTotemLife") <= 0 {
		warn(a.r, a.source, "Для расчёта взрыва укажите базовое здоровье тотема.")
	}
	assumption(a.r, a.source, "Взрыв учитывается при заданной гибели тотема до конца его действия. Без гибели учитывается только множитель здоровья.")
}

func (f *fight) totemDuration(g *damageGroup, duration float64) float64 {
	s := g.damage.Stats
	if death := s["TotemDeathAfter"]; death > 0 && death < duration {
		duration = death
		if f.now+death <= f.seconds+timeEpsilon {
			f.dyingTotems = append(f.dyingTotems, totemDeath{g, f.now + death})
		}
	}
	f.startFonts(g, duration)
	return duration
}

type totemDeath struct {
	group *damageGroup
	at    float64
}

func (f *fight) explodeTotems() {
	pending := f.dyingTotems[:0]
	for _, event := range f.dyingTotems {
		if event.at > f.now+timeEpsilon {
			pending = append(pending, event)
			continue
		}
		g := event.group
		g.deaths++
		damage := totemExplosion(f.againstArmour(g))
		g.deathDamage += damage
		if damage > 0 {
			f.record(&damageGroup{id: splinterExplosion, index: g.index}, "trigger", damage, 0)
		}
	}
	f.dyingTotems = pending
}

// У взрыва собственная базовая вероятность критического удара.
// Это урон по области, без множителей атаки или чар снаряда.
func totemExplosion(d native.SkillDamage) float64 {
	s := d.Stats
	scope := native.HitScope("secondary", "physical")
	scope["area"] = true
	radius := s["TotemDeathRadius"] * math.Sqrt(max(0, d.Mods.Resolve("SkillArea", scope).Apply(1, modifier.Exact)))
	if s["TotemDeathDistance"] > radius || s["TotemMaximumLife"] <= 0 {
		return 0
	}
	var mods modifier.List
	for _, m := range d.Mods {
		if m.Stat == "CritChance" && m.Kind == modifier.Base && strings.HasSuffix(m.Source, ".critical") {
			continue
		}
		mods = append(mods, m)
	}
	mods.Add("CritChance", modifier.Base, s["TotemDeathBaseCrit"], "totem.death")
	chance, bonus := native.CriticalStats(mods, scope)
	base := s["TotemMaximumLife"] * s["TotemDeathDamagePct"] / 100
	average := mods.Resolve("Damage", scope).Apply(base, modifier.Exact) * (1 + chance*bonus/10000)
	return d.Target.PhysicalHit(average, chance, bonus) * (1 + d.Target.PhysicalTakenPct()/100)
}

func (g *damageGroup) addTotemDeaths(p *native.Contribution, s map[string]float64) {
	if g.deaths == 0 || s["RotationSeconds"] <= 0 {
		return
	}
	dps := g.deathDamage / s["RotationSeconds"]
	s["TotemDeaths"] += g.deaths
	p.Hits += dps
	p.Parts.Add("Physical", dps)
}

// Взрыв принадлежит той же группе, но происходит отдельно от залпов.
// Выделяем его долю из общего урона группы для посекундной диаграммы.
func (g *damageGroup) splitExplosion(profile *damageProfile, profiles map[combatKey]damageProfile, s map[string]float64, hit float64) {
	if g.deaths == 0 || s["RotationSeconds"] <= 0 {
		return
	}
	dps := g.deathDamage * hit / s["RotationSeconds"]
	s["TotemDeathDPS"] += dps
	profile.direct.Add("Physical", -dps)
	profile.impactDPS -= dps
	profile.totalDPS -= dps
	key := combatKey{g.index, splinterExplosion}
	blast := profiles[key]
	blast.impactDPS += dps
	blast.totalDPS += dps
	blast.direct.Add("Physical", dps)
	profiles[key] = blast
}
