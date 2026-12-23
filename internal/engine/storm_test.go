package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func stormModel(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := supportModel(t)
	for id, hi := range map[string]float64{arcID: 20, orbID: 8, rainID: 5, boltID: 13, stormID: 0, remnantsID: 0} {
		w.Gems = append(w.Gems, gem{ID: id, Damage: map[int][]any{1: {"lightning", 1.0, hi}}})
	}
	group := func(id string, supports ...string) build.Group {
		g := build.Group{Enabled: true, Gems: []build.Gem{{ID: id, Level: 1, Enabled: true}}}
		for _, s := range supports {
			g.Gems = append(g.Gems, build.Gem{ID: "Metadata/Items/" + s, Level: 1, Enabled: true})
		}
		return g
	}
	m.Groups = []build.Group{
		group(arcID, "Gem/SupportGemLivingLightningTwo", "Gem/SupportGemStaticShocks"),
		group(orbID, "Gems/SupportGemUnleash", "Gems/SupportGemCoursingCurrentTwo", "Gems/SupportGemLightningExposure", "Gem/SupportGemStripAway"),
		group(rainID), group(stormID, "Gems/SupportGemElementalFocus"),
		group(remnantsID, "Gems/SupportGemClarity", "Gem/SupportGemInterlude"),
	}
	m.Config = map[string]build.ConfigValue{
		"singleOrbCast": {Value: "true"}, "campaignSpirit": {Value: "100"},
		"critChance": {Value: "0"}, "shockChance": {Value: "0"},
		"customMods": {Value: "+2 to Limit for Elemental Skills\nYou have Arcane Surge\nTrigger Elemental Storm on Critical Hit with Spells\nGrants Skill: Level 1 Lightning Bolt\nTrigger Lightning Bolt Skill on Critical Hit\nRemnants you create reappear once, 3 seconds after being collected"},
	}
	return w, m
}

func TestStormSequence(t *testing.T) {
	w, m := stormModel(t)
	r := modelResult(t, w, m)
	s := r.Stats
	checkValues(t, r, map[string]float64{"Group2Uses": 1, "Group3Uses": 1, "UnleashRepeats": 2, "PeakOrbs": 3, "OrbDischarges": 18, "LightningExposurePct": 39, "PeakShockPct": 20, "ArcaneSurge": 1, "Group4Uses": 0, "ChoirBoltUses": 0, "StaticShocksDPS": 0, "ManaPerRemnant": 35})
	if s["Group1Uses"] <= 1 || s["LivingLightningDPS"] <= 0 || s["InfusedArcs"] <= 0 || s["RotationShockUptimePct"] >= 100 {
		t.Fatal(s)
	}
	if s["FullDPS"] != modelResult(t, w, m).Stats["FullDPS"] {
		t.Fatal("Результат не воспроизводится")
	}
	m.Config["outsideOrbs"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"OrbDischarges": 6, "Group2Uses": 1})
	m.Groups[2].Enabled = false
	if modelResult(t, w, m).Stats["LightningExposurePct"] != 0 {
		t.Fatal("Нет промокания и нет самостоятельного шока")
	}
}

func TestStormCriticalCooldownAndTotals(t *testing.T) {
	w, m := stormModel(t)
	m.Config["critChance"] = build.ConfigValue{Value: "100"}
	m.Config["shockChance"] = build.ConfigValue{Value: "100"}
	s := modelResult(t, w, m).Stats
	for _, key := range []string{"Group4DPS", "ChoirBoltDPS", "StaticShocksDPS", "ManaRemnantsCollected", "RemnantEchoes", "TriggeredDPS"} {
		if !(s[key] > 0) {
			t.Fatalf("%s = %v", key, s[key])
		}
	}
	if s["Group4Uses"] > 4 || s["ChoirBoltUses"] > 20 || s["Group4Hits"] > 20*s["Group4Uses"] {
		t.Fatal("Нарушена перезарядка или длительность")
	}
	sum := s["Group1DPS"] + s["Group2DPS"] + s["Group3DPS"] + s["Group4DPS"] + s["ChoirBoltDPS"]
	if math.Abs(sum-s["FullDPS"]) > 1e-7 {
		t.Fatalf("Двойной учёт %v / %v", sum, s["FullDPS"])
	}
	m.Config["skipRemnants"] = build.ConfigValue{Value: "true"}
	s = modelResult(t, w, m).Stats
	if s["RemnantEchoes"]+s["ManaRemnantsCollected"]+s["InfusedArcs"] > 0 {
		t.Fatal("Подбор выключен")
	}
}

func TestStormCostAndLevel(t *testing.T) {
	w, m := stormModel(t)
	for i, g := range w.Gems {
		if g.ID == arcID {
			w.Gems[i].Damage[14] = []any{"lightning", 14.0, 263.0}
		}
	}
	m.Config["customMods"] = build.ConfigValue{Value: "+3 to Level of all Lightning Spell Skills\nGain 20% of Damage as Extra Lightning Damage\n50% increased Mana Cost Efficiency"}
	m.Groups = m.Groups[:1]
	m.Groups[0].Gems = []build.Gem{rotationGem("SkillGemArc", 10), rotationGem("SupportGemLightningMastery", 1)}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EffectiveGemLevel": 14, "ExtraLightningPct": 20, "base.lightning.max": 263, "ManaCostEfficiency": 50})
	if r.Stats["ManaCost"] != math.Floor(r.Stats["BaseManaCost"]/1.5) || m.Groups[0].Gems[0].Level != 10 {
		t.Fatal("Расход или исходный уровень")
	}
	m.Groups[0].Gems[1].Enabled = false
	if modelResult(t, w, m).Stats["EffectiveGemLevel"] != 13 {
		t.Fatal("Выключенная поддержка повысила уровень")
	}
}

func TestStormCriticalResistance(t *testing.T) {
	d := native.SkillDamage{Stats: map[string]float64{"CritChance": 50, "CritBonus": 100, "LightningAverage": 150}, Target: native.Target{Resist: map[string]float64{"Lightning": 60}}}
	d.Mods.Add("CritIgnoreLightning", modifier.Base, 1, "amulet")
	if got := d.Calculate(1, nil).Hits; math.Abs(got-120) > 1e-7 {
		t.Fatal(got)
	}
	d.Target.Resist["Lightning"] = -30
	if got := d.Calculate(1, nil).Hits; math.Abs(got-165) > 1e-7 {
		t.Fatal(got)
	}
}

func TestStormRepeatPenaltyAndNoEarlyHit(t *testing.T) {
	w, m := stormModel(t)
	m.Groups = m.Groups[1:2]
	r := modelResult(t, w, m)
	if r.Stats["Group1Uses"] != 1 || r.Stats["Group1Hits"] != 6 {
		t.Fatal("По два залпа у каждой сферы")
	}
	repeated := r.Stats["FullDPS"]
	m.Groups[0].Gems[1].Enabled = false
	single := modelResult(t, w, m)
	if math.Abs(single.Stats["FullDPS"]*2-repeated) > 1e-7 {
		t.Fatal("Повторы должны наносить половину урона")
	}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	if modelResult(t, w, m).Stats["FullDPS"] != 0 {
		t.Fatal("До первого разряда нет урона")
	}
}

func TestStormElectrocutionAndSupports(t *testing.T) {
	w, m := stormModel(t)
	m.Config["customMods"] = build.ConfigValue{Value: "Lightning damage from Hits Contributes to Electrocution Buildup"}
	m.Config["electrocutionThreshold"] = build.ConfigValue{Value: "1"}
	m.Groups = m.Groups[:1]
	s := modelResult(t, w, m).Stats
	if s["Electrocutions"] != 2 || s["StaticShocksDPS"] <= 0 || s["ShocksApplied"] != 0 {
		t.Fatal("Накопление электризации без шока", s["Electrocutions"], s["StaticShocksDPS"])
	}
	m.Config["thresholdMode"] = build.ConfigValue{Value: "manual"}
	delete(m.Config, "electrocutionThreshold")
	s = modelResult(t, w, m).Stats
	if s["Electrocutions"] != 0 || s["StaticShocksDPS"] != 0 || s["ElectrocutionDamage"] <= 0 {
		t.Fatal("Порог электризации не задан")
	}
}

func TestStormEquipmentAndThresholds(t *testing.T) {
	w, m := supportModel(t)
	w.Items = append(w.Items, flaskBases()...)
	w.Items[0].Defence[2] = 100
	m.Slots = map[string]int{"Flask 2": 1, "Charm 1": 2, "Helmet": 3}
	m.Items = []build.Item{
		{ID: 1, Raw: "Item Class: Mana Flasks\nRarity: NORMAL\nUltimate Mana Flask\n--------\nRecovers 310 Mana over 3 Seconds\nConsumes 10 of 75 Charges on use"},
		{ID: 2, Raw: "Item Class: Charms\nRarity: NORMAL\nThawing Charm\n--------\nGrants Immunity to Freeze\nUsed when you become Frozen"},
		{ID: 3, Raw: "Rarity: NORMAL\nBrimmed Helm"},
	}
	m.Config = map[string]build.ConfigValue{"customMods": {Value: "70% increased Energy Shield from Equipped Helmet\nAdd 20% of maximum Energy Shield to your Stun Threshold\nAdd 20% of maximum Energy Shield to your Ailment Threshold"}}
	r := modelResult(t, w, m)
	s := r.Stats
	checkValues(t, r, map[string]float64{"ManaFlaskUses": 7, "ManaFlaskAmount": 310, "FreezeCharm": 1, "EnergyShield": 170})
	if s["StunThreshold"] != math.Floor(s["Life"]+.2*s["EnergyShield"]) {
		t.Fatal("Порог оглушения")
	}
	if s["AilmentThreshold"] != math.Floor(s["Life"]/2+.2*s["EnergyShield"]) {
		t.Fatal("Порог состояний")
	}
}

func TestStormSkillVersions(t *testing.T) {
	if formulaRevision("8") == revision() {
		t.Fatal("Новая версия должна отличаться")
	}
	w, m := stormModel(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "120"}
	s := modelResult(t, w, m).Stats
	if s["Group3Uses"] < 8 || s["Group2Uses"] != 1 || s["FullDPS"] <= 0 || s["ExposureUptimePct"] > 100 {
		t.Fatal("Нарушена ротация долгого боя")
	}
}
