package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestArchmageCostsAndDeficit(t *testing.T) {
	w, m := supportModel(t)
	a := rotationGem("SkillGemArchmage", 10)
	a.ID = "Metadata/Items/Gem/SkillGemArchmage"
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}}
	before := modelResult(t, w, m).Stats
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{a}})
	r := modelResult(t, w, m)
	s := r.Stats
	checkValues(t, r, map[string]float64{"ArchmageGainPct": math.Floor(before["Mana"]/100) * 4, "ArchmageCost": before["Mana"] * .071, "ManaCost": math.Floor(before["BaseManaCost"] + before["Mana"]*.071)})
	if s["DirectHitDPS"] <= before["DirectHitDPS"] {
		t.Fatalf("Архимаг не изменил урон %g → %g, расход %g", before["DirectHitDPS"], s["DirectHitDPS"], s["ManaCost"])
	}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	r = modelResult(t, w, m)
	if r.Stats["SpiritReservationDeficit"] <= 0 || r.Stats["ArchmageCost"] != 0 || r.Stats["ManaCost"] != before["ManaCost"] {
		t.Fatal("Усиление без духа")
	}
}

func TestCurseLimitLevelAndQuality(t *testing.T) {
	w, m := supportModel(t)
	curse := rotationGem("SkillGemHypothermia", 10)
	curse.Quality = 20
	m.Config = map[string]build.ConfigValue{"enemyLevel": {Value: "70"}}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{curse}})
	plain := modelResult(t, w, m).Stats
	m.Config["enemyCursedByYou"] = build.ConfigValue{Value: "true"}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemConductivity", 10)}})
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ActiveCurses": 1, "HypothermiaPlayerMagnitude": 28, "HypothermiaPlayerDelay": 1.5, "HypothermiaPlayerDuration": 6.6, "EnemyColdResist": plain["EnemyColdResist"] - 28})
	if r.Stats["DirectHitDPS"] <= plain["DirectHitDPS"] || r.Stats["EnemyLightningResist"] != plain["EnemyLightningResist"] {
		t.Fatal("Не соблюдены условия проклятия")
	}
	m.Groups = m.Groups[:2]
	m.Groups[1].Gems[0] = rotationGem("SkillGemDespair", 10)
	if modelResult(t, w, m).Stats["ActiveCurses"] != 0 {
		t.Fatal("Превышен допустимый уровень цели")
	}
	m.Config["enemyLevel"] = build.ConfigValue{Value: "52"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ActiveCurses": 1, "DespairPlayerMagnitude": 41})
}

func TestCurseSupportScope(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"enemyCursedByYou": {Value: "true"}, "enemyLevel": {Value: "50"}}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemVulnerability", 10)}})
	plain := modelResult(t, w, m).Stats
	m.Groups[1].Gems = append(m.Groups[1].Gems, rotationGem("SupportGemInspirationTwo", 1), rotationGem("SupportGemPersistenceTwo", 1))
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"CurseArmourReduction": 1136, "VulnerabilityPlayerDuration": 8.4 * 1.35, "ManaCost": plain["ManaCost"]})
	if r.Stats["VulnerabilityPlayerManaCost"] <= 0 || r.Stats["VulnerabilityPlayerManaCost"] >= plain["VulnerabilityPlayerManaCost"] {
		t.Fatalf("Расход проклятия %g → %g", plain["VulnerabilityPlayerManaCost"], r.Stats["VulnerabilityPlayerManaCost"])
	}
}

func TestNewWeaponActions(t *testing.T) {
	w, m := maceBuild(t)
	g := rotationGem("SkillGemLeapSlam", 10)
	w.Gems = append(w.Gems, gem{ID: g.ID})
	m.Groups[0].Gems[0] = g
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 226})
	if r.Stats["FullDPS"] <= 0 {
		t.Fatal("Нет попаданий в ротации")
	}
	g.ID = "Metadata/Items/Gems/SkillGemLightningSpear"
	w.Gems = append(w.Gems, gem{ID: g.ID})
	m.Groups[0].Gems[0] = g
	if modelResult(t, w, m).Stats["FullDPS"] != 0 {
		t.Fatal("Умение копья с булавой")
	}
	w.Items[0] = baseItem{Name: "Hardwood Spear", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear1", Weapon: [4]int{5, 9, 625, 500}}}
	m.Items[0].Raw = "Hardwood Spear"
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 211})
	if r.Stats["FullDPS"] <= 0 || clientmeta.Attacks(g.ID)[0].Conversion != 80 {
		t.Fatal("Нет урона копья")
	}
}

func TestJewelWithoutEquipment(t *testing.T) {
	c := Calculator{sockets: map[int]bool{7: true}}
	m := build.Model{Nodes: []int{7}, PassiveJewels: map[string]int{"7": 1}, WeaponSet: 1, PassiveAllocations: map[string]build.TreeAllocationMode{"7": build.AllocationWeaponSet2}}
	if len(c.equipped(m)) != 0 {
		t.Fatal("Самоцвет чужого набора")
	}
	m.WeaponSet = 2
	if c.equipped(m)["Socket 7"] != 1 || m.Slots != nil {
		t.Fatal("Самоцвет в пустой экипировке")
	}
}

func TestActionEcho(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}}
	g := rotationGem("SkillGemIceNova", 10)
	w.Gems = append(w.Gems, gem{ID: g.ID, Damage: map[int][]any{10: {"cold", 45., 55.}}})
	m.Groups[0].Gems = []build.Gem{g, rotationGem("SupportGemSpellEcho", 1)}
	r := modelResult(t, w, m)
	s := r.Stats
	checkValues(t, r, map[string]float64{"SpellEchoes": 1, "EchoAreaIncreasePct": 40})
	if s["Group1Uses"] <= 0 || s["FullDPS"] <= 0 || s["Group1Uses"] > math.Ceil(5*s["UsesPerSecond"]) {
		t.Fatalf("Число применений за 10 секунд %g при скорости %g", s["Group1Uses"], s["UsesPerSecond"])
	}
}

func TestPreviousSnapshotIdentifiers(t *testing.T) {
	const id = "20960e4bdadf53ed217471a73dc910a464bab24895424724da2f55bd8c9d3c33"
	if !previousSnapshot(id) || previousSnapshot("0"+id[1:]) || previousSnapshot("") {
		t.Fatal("Ожидался точный отпечаток снимка версии 6.0.0")
	}
}

func TestSeriesSeparation(t *testing.T) {
	g := rotationGem("SkillGemFallingThunder", 10)
	if len(clientmeta.Attacks(g.ID)) == 0 {
		t.Fatal("Нет данных удара")
	}
	if projectileWeapon("staff", g) {
		t.Fatal("Основной удар посоха ошибочно признан снарядом")
	}
	g.StatSet = 2
	if !projectileWeapon("staff", g) {
		t.Fatal("Нужен снаряд завершающего действия")
	}
}

func TestBloodiedBladeAndOpenWound(t *testing.T) {
	w, m := perforateModel(t)
	hit := rotationGem("SkillGemBloodiedBlade", 10)
	w.Gems = append(w.Gems, gem{ID: hit.ID})
	m.Groups[0].Gems = []build.Gem{hit}
	initial := modelResult(t, w, m).Stats
	if initial["Group1Uses"] <= 0 || initial["AttackAttempts"] != 2*initial["Group1Uses"] {
		t.Fatal("Ожидалось два удара за применение")
	}
	m.Config["frenzyCharges"] = build.ConfigValue{Value: "1"}
	charged := modelResult(t, w, m).Stats
	if charged["AttackAttempts"] != 2*charged["Group1Uses"]+1 || charged["Group1BleedDPS"] <= 0 {
		t.Fatal("Не учтён взрыв при трате заряда")
	}
	m.Groups[0].Gems = append(m.Groups[0].Gems, rotationGem("SupportGemOpenWoundTwo", 1))
	wound := modelResult(t, w, m).Stats
	if wound["OpenWoundTakenPct"] <= 0 || wound["OpenWoundTakenPct"] > 15 || wound["FullDPS"] <= charged["FullDPS"] {
		t.Fatalf("Открытая рана %g%%, урон %g → %g", wound["OpenWoundTakenPct"], charged["FullDPS"], wound["FullDPS"])
	}
}

func TestPerforateGearAndBoost(t *testing.T) {
	w, m := perforateModel(t)
	m.Groups[0].Gems[1] = rotationGem("SupportGemCrescendoThree", 1)
	m.Groups[0].Gems[0].Quality = 20
	m.Config["perforateReadied"] = build.ConfigValue{Value: "true"}
	m.Items[0].Raw += "\n+3 to Level of all Melee Skills\n25% increased Attack Speed while Leeching\nLife Leech effects are not removed when Unreserved Life is Filled"
	r := modelResult(t, w, m)
	s := r.Stats
	checkValues(t, r, map[string]float64{"EffectiveGemLevel": 8, "ReadiedPhysicalGainPct": 20, "Group1DrillContacts": s["Group1FinalStrikes"] * 3})
	if s["Group1FinalStrikes"] <= 0 || r.Modifiers.Resolve("RetainLifeLeech", nil).Base != 1 {
		t.Fatal("Усиление предками или похищение пропущено")
	}
	m.Config["leechingLife"] = build.ConfigValue{Value: "true"}
	if modelResult(t, w, m).Stats["Speed"] <= s["Speed"] {
		t.Fatal("Нет ускорения при похищении")
	}
}

func TestRageSupport(t *testing.T) {
	w, m := perforateModel(t)
	m.Groups[0].Gems[1] = rotationGem("SupportGemRage", 1)
	s := modelResult(t, w, m).Stats
	if s["RotationRageRestored"] <= 0 || s["RotationRageRemaining"] > 30 {
		t.Fatal("Ярость не учитывается или превышает предел")
	}
}

func TestRecoveryBeforeDamage(t *testing.T) {
	s := map[string]float64{"LifeUnreserved": 100, "LifeBeforeHitPct": 25, "EstimatedHitTaken": 45, "DefenceRollFactor": 1}
	p := defenceSeries{life: 40}
	p.take(s)
	if p.life != 10 {
		t.Fatalf("Восстановление перед ударом должно спасти от гибели, осталось %g", p.life)
	}
}

func TestCurseAreaSupport(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"enemyCursedByYou": {Value: "true"}, "enemyLevel": {Value: "50"}}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemEnfeeble", 20)}})
	base := modelResult(t, w, m).Stats
	m.Groups[1].Gems = append(m.Groups[1].Gems, rotationGem("SupportGemMagnifiedEffectTwo", 1))
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnfeeblePlayerRadius": 3.1 * math.Sqrt(1.45), "EnfeeblePlayerMagnitude": base["EnfeeblePlayerMagnitude"]})
}
