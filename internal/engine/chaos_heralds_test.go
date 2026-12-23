package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	decayGemID  = "Metadata/Items/Gem/SkillGemHeraldOfChayula"
	plagueGemID = "Metadata/Items/Gem/SkillGemHeraldOfPlague"
)

func heraldModel(t *testing.T, id string) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Gems = append(w.Gems, gem{ID: id})
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{{ID: id, Level: 10, Enabled: true}}})
	return w, m
}

func TestPlagueHeraldPoisonedKills(t *testing.T) {
	w, m := heraldModel(t, plagueGemID)
	m.Config["baseKills"] = build.ConfigValue{Value: "2"}
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "3"}
	m.Config["plaguePoisonDPS"] = build.ConfigValue{Value: "50"}
	m.Config["plaguePoisonRemaining"] = build.ConfigValue{Value: "1.5"}
	idle := modelResult(t, w, m)
	checkValues(t, idle, map[string]float64{"PlagueSpreadRadius": 16, "PlagueHinderChance": 19, "PlagueTransfers": 0, "SpiritReserved": 30})
	m.Config["plaguePoisonedKills"] = build.ConfigValue{Value: "5"}
	m.Groups[1].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{"PlagueHinderChance": 39, "PlagueSpreads": 2, "PlagueTransfers": 6,
		"PlagueExpectedHinders": 2.34, "PlagueSpreadDamage": 450, "FullDPS": idle.Stats["FullDPS"]})
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "20"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"PlagueSpreadLimit": 4, "PlagueTransfers": 8, "PlagueSpreadDamage": 600})
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"PlagueTransfers": 0, "PlagueExpectedHinders": 0})
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	if got := modelResult(t, w, m).Stats["PlagueHinderChance"]; got != 0 {
		t.Fatal("Вестник действует при нехватке духа", got)
	}
}

func TestDecayHeraldAttackSources(t *testing.T) {
	f := &fight{}
	f.gems.stats = map[string]float64{"ChayulaDecayPerHit": 29, "ChayulaDamagePerDecay": 1}
	f.gems.decay.killingHit = 2
	d := native.SkillDamage{Stats: map[string]float64{"HitChance": 50}}
	for _, g := range []damageGroup{
		{id: earthshatterID, minion: true}, {id: earthshatterID, actor: &actorHit{}},
		{id: "Metadata/Items/Gems/SkillGemHeraldOfIce"}, {id: decayGemID}, {id: arcID},
	} {
		g.damage = d
		f.decayAttack(&g)
	}
	if f.gems.decay.amount != 0 {
		t.Fatal("Лишнее Разложение", f.gems.decay.amount)
	}
	g := damageGroup{id: earthshatterID, damage: d}
	for range 4 {
		f.decayAttack(&g)
	}
	f.decayAttack(&g)
	s := f.gems.stats
	if s["ChayulaExplosions"] != 1 || s["ChayulaExplosionDamage"] != 58 || s["DecayConsumed"] != 58 || f.gems.decay.amount != 14.5 {
		t.Fatal("Неверный расход при смертельном попадании", s, f.gems.decay.amount)
	}
}

func TestDecayHeraldWrathThresholdAndTime(t *testing.T) {
	w, m := heraldModel(t, decayGemID)
	m.Groups[0].Enabled = false
	m.MainGroup = 2
	m.Config["initialDecay"] = build.ConfigValue{Value: "291"}
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "3"}
	m.Groups[1].Gems[0].Quality = 20
	idle := modelResult(t, w, m)
	checkValues(t, idle, map[string]float64{"ChayulaIndicator": 291, "ChayulaDecayPerHit": 29, "ChayulaExplosionRadius": 24, "ChayulaDecayRemaining": 291})
	m.Config["dreamersWrathAtDecay"] = build.ConfigValue{Value: "291"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	// В конце последней секунды осталось 590 мс из требуемых 600.
	f := budget(m, idle.Stats)
	f.gems.setup(m, idle.Stats)
	f.now = .41
	f.dreamersWrath()
	if f.gems.decay.amount != 291 || f.now != 1 {
		t.Fatal("Незавершённое применение", f.gems.decay.amount, f.now)
	}
	used := modelResult(t, w, m)
	checkValues(t, used, map[string]float64{"DreamersWrathSeconds": .6, "DreamersWrathUses": 1,
		"DecayConsumed": 291, "ChayulaDecayRemaining": 0, "ChayulaExplosionDamage": 291, "NearbyRawExplosionDPS": 873})
	if used.Stats["FullDPS"] != 0 {
		t.Fatal("Урон по соседям попал в урон по одной цели")
	}
}

func TestDecayHeraldSharesBudgetWithAttacks(t *testing.T) {
	w, m := heraldModel(t, decayGemID)
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	base := modelResult(t, w, m)
	m.Config["dreamersWrathAtDecay"] = build.ConfigValue{Value: "29"}
	s := modelResult(t, w, m).Stats
	if s["DreamersWrathUses"] == 0 || s["Group1Uses"] >= base.Stats["Group1Uses"] {
		t.Fatal("Гнев не занимает время", s["Group1Uses"], s["DreamersWrathUses"])
	}
	if math.Abs(s["DecayApplied"]-s["DecayConsumed"]-s["ChayulaDecayRemaining"]) > 1e-8 {
		t.Fatal("Нарушен баланс Разложения")
	}
	m.Groups[1].Gems[0].Enabled = false
	if modelResult(t, w, m).Stats["ChayulaDecayApplied"] > 0 {
		t.Fatal("Вестник действует после отключения")
	}
}

func TestDecayLethalHitInsideSeries(t *testing.T) {
	f := &fight{}
	f.gems.stats = map[string]float64{"ChayulaDecayPerHit": 29, "ChayulaDamagePerDecay": 1}
	f.gems.decay.killingHit = 2
	g := damageGroup{id: earthshatterID}
	g.damage.Target.HitsPerUse = 3
	f.decayAttack(&g)
	if f.gems.stats["ChayulaDecayConsumed"] != 58 || f.gems.decay.amount != 29 {
		t.Fatal("Последнее попадание серии не должно усиливать взрыв предыдущей цели")
	}
}
