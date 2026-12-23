package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestExtraDamageUsesOriginalRange(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"AttackDamagePct": 100}}
	addRange(&r, "physical", weaponStats{Min: 100, Max: 100}, 1, "test")
	r.Modifiers.Add("Seconds", modifier.Base, 1, "test")
	r.Modifiers.Add("GainCold", modifier.Base, 20, "test")
	r.Modifiers.Add("Damage.cold", modifier.Increase, 50, "test")
	r.Modifiers.Add("ExtraLightning", modifier.Base, 10, "test")
	r.Modifiers.Add("PhysicalAsExtraChaos", modifier.Base, 5, "test")
	r.Modifiers.Add("Damage.attackPhysical", modifier.Increase, 12, "test")
	count := len(r.Modifiers)
	for range 2 {
		hit, err := combinedHit(&r, "projectileAttack", "physical")
		if err != nil || hit.Average != 157 || len(r.Modifiers) != count {
			t.Fatalf("Средний урон и исходные диапазоны %v %v %v", hit, r.Stats, err)
		}
	}
}

func TestProjectileChoiceAndDistance(t *testing.T) {
	m := build.Model{MainGroup: 1, Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gem/SkillGemFireball", Enabled: true, StatSet: 1}}}}, Config: map[string]build.ConfigValue{}}
	r := calculation.Result{Stats: map[string]float64{}}
	if spellKind(m, &r) != "projectileSpell" {
		t.Fatal("Нет признака снаряда из данных клиента")
	}
	m.Config["projectileSpell"] = build.ConfigValue{Value: "false"}
	if spellKind(m, &r) != "spell" {
		t.Fatal("Не учтён ручной выбор")
	}
	r.Modifiers = modifier.Additional("Projectiles deal 15% increased Damage with Hits against Enemies within 2m", "tree")
	m.Config["enemyDistance"] = build.ConfigValue{Value: "2.01"}
	closeProjectile(m, &r, "projectileSpell")
	m.Config["enemyDistance"] = build.ConfigValue{Value: "2"}
	closeProjectile(m, &r, "spell")
	closeProjectile(m, &r, "projectileSpell")
	if r.Modifiers.Resolve("Damage", native.HitScope("projectileSpell", "fire")).Increased != 15 {
		t.Fatal(r.Modifiers)
	}
}

func TestQualityOnActiveSetOnly(t *testing.T) {
	m := build.Model{Class: "Mercenary", AscendancyID: 3, WeaponSet: 1, Nodes: []int{55582, 34882},
		PassiveAllocations: map[string]build.TreeAllocationMode{"34882": build.AllocationWeaponSet2},
		Groups:             []build.Group{{Enabled: true, Gems: []build.Gem{{Enabled: true, Quality: 10}, {Enabled: true, Quality: 12}}}}}
	r := calculation.Result{Stats: map[string]float64{}}
	first := withSkillQuality(m, &r)
	m.WeaponSet = 2
	second := withSkillQuality(m, &r)
	if first.Groups[0].Gems[0].Quality != 12 || second.Groups[0].Gems[0].Quality != 14 || m.Groups[0].Gems[0].Quality != 10 || second.Groups[0].Gems[1].Quality != 12 {
		t.Fatal(first.Groups, second.Groups, m.Groups)
	}
}

func TestMoteCountsRespectRequirementsAndOverrides(t *testing.T) {
	m := build.Model{Groups: []build.Group{
		{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemArc", Enabled: true}, {ID: "Metadata/Items/Gems/SkillGemFrostbolt"}}},
		{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemIceStrike", Enabled: true}}},
		{Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemArc", Enabled: true}}},
	}, Config: map[string]build.ConfigValue{"dexterityMotes": {Value: "1"}, "strengthMotes": {Value: "4"}}}
	r := calculation.Result{Stats: map[string]float64{}}
	addMotes(m, &r, build.Gem{ID: barrierGem})
	if r.Stats["IntelligenceMotes"] != 6 || r.Stats["StrengthMotes"] != 0 || r.Stats["DexterityMotesMax"] != 4 || r.Stats["DexterityMotes"] != 1 || len(messages(r.Issues)) != 1 {
		t.Fatal(r.Stats, r.Issues)
	}
	if r.Modifiers.Resolve("Armour", nil).Increased <= 0 || r.Modifiers.Resolve("Life", nil).Increased != 0 {
		t.Fatal(r.Modifiers)
	}
}

func TestBombWindowAndDirectDamage(t *testing.T) {
	target := native.Target{Resist: map[string]float64{"Cold": 50}}
	s := map[string]float64{"HitDPS": 200, "ColdAverage": 100, "HitChance": 80, "UsesPerSecond": 2}
	g := damageGroup{damage: native.SkillDamage{Target: target, Stats: s}}
	r := calculation.Result{Stats: s}
	g.selectedDPS(&r)
	if s["DamagePerAttempt"] != 40 || s["DirectHitDPS"] != 80 {
		t.Fatal(s)
	}
	bomb := damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"BombExposurePct": 30, "BombExposureSeconds": 4}}}
	var w bombWindow
	w.start(&bomb, 1)
	during := g
	w.apply(&during, 4.99)
	during.selectedDPS(&r)
	if s["DirectHitDPS"] != 128 || target.Resist["Cold"] != 50 {
		t.Fatal(s, target)
	}
	w.apply(&g, 5)
	g.selectedDPS(&r)
	if s["DirectHitDPS"] != 80 {
		t.Fatal(s)
	}
}

func TestPublishedRevisionRecognizedAfterPatch(t *testing.T) {
	for _, number := range []string{"33", "37", "38"} {
		previous := formulaRevision(number)
		if !previousSnapshot(previous) || previous == revision() {
			t.Fatalf("Не различаются редакции формул %s и %s при одинаковом клиенте", number, formulaVersion)
		}
	}
}

func TestReopenBuildFromEngine7130(t *testing.T) {
	const input = `<PathOfBuilding2><Build level="90" className="Witch" dataRevision="dbb0818615ee72877edacc4130e726987f02439e87dc28bcdf255a73ef03f6ed"/></PathOfBuilding2>`
	doc, err := build.Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkVersion(doc, "1.0.0", "1.0.0", revision()); err != nil {
		t.Fatal(err)
	}
	if err := checkVersion(doc, "0.5.5", "1.0.0", revision()); err == nil {
		t.Fatal("Несовместимая версия дерева принята")
	}
}

func TestTemporaryBuffsAreOptIn(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{}}
	r := calculation.Result{Stats: map[string]float64{}}
	skillBuffs(m, &r, "spell")
	if len(r.Modifiers) != 0 {
		t.Fatal(r.Modifiers)
	}
	m.Config["purpleFlames"] = build.ConfigValue{Value: "10"}
	m.Config["unholyMight"] = build.ConfigValue{Value: "true"}
	m.Config["demonFormLevel"] = build.ConfigValue{Value: "18"}
	m.Config["demonflame"] = build.ConfigValue{Value: "10"}
	skillBuffs(m, &r, "spell")
	scope := native.HitScope("spell", "cold")
	if r.Modifiers.Resolve("GainChaos", nil).Base != 100 || r.Modifiers.Resolve("Speed", scope).Increased != 24 || r.Modifiers.Resolve("Damage", scope).MoreFactor != 1.3 {
		t.Fatal(r.Modifiers)
	}
	if r.Modifiers.Resolve("Speed", native.HitScope("melee", "physical")).Known {
		t.Fatal("Скорость чар усилила атаку")
	}
	m.Config["purpleFlames"] = build.ConfigValue{Value: "11"}
	if buffCount(m, &r, "purpleFlames", 10) != 0 || len(messages(r.Issues)) != 1 {
		t.Fatal(r.Issues)
	}
}

func TestBreachLevelScalesEachFlame(t *testing.T) {
	for level, want := range map[string]float64{"1": 70, "16": 90, "18": 100, "19": 100, "40": 130} {
		m := build.Model{Config: map[string]build.ConfigValue{"breachLevel": {Value: level}, "purpleFlames": {Value: "10"}}}
		var r calculation.Result
		purpleFlames(m, &r)
		if got := r.Modifiers.Resolve("GainChaos", nil).Base; got != want {
			t.Fatalf("Уровень %s, прибавка %v вместо %v", level, got, want)
		}
	}
}

func TestLightningSkillSpeedByTag(t *testing.T) {
	m := build.Model{MainGroup: 1, Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemArc", Enabled: true}}}}}
	r := calculation.Result{Stats: map[string]float64{}, Modifiers: modifier.Additional("5% increased Attack and Cast Speed with Lightning Skills", "tree")}
	skillBuffs(m, &r, "spell")
	if r.Modifiers.Resolve("Speed", native.HitScope("spell", "cold")).Increased != 5 {
		t.Fatal(r.Modifiers)
	}
	m.Groups[0].Gems[0].ID = frostboltID
	r.Modifiers = r.Modifiers[:1]
	skillBuffs(m, &r, "spell")
	if r.Modifiers.Resolve("Speed", native.HitScope("spell", "lightning")).Known {
		t.Fatal("Дополнительный урон подменил метку умения")
	}
}

func TestPresenceUsesStrongestExposure(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"presenceDistance": {Value: "4.1"}, "enemyUnique": {Value: "true"}}}
	r := calculation.Result{Stats: map[string]float64{}, Modifiers: modifier.Additional("Enemies in your Presence have Exposure", "tree")}
	target := native.Target{Resist: map[string]float64{"Cold": 40}}
	presenceExposure(m, &r, &target)
	if target.Resist["Cold"] != 40 {
		t.Fatal(target)
	}
	r.Modifiers.Add("PresenceArea", modifier.Increase, 21, "test")
	presenceExposure(m, &r, &target)
	if target.Resist["Cold"] != 25 || r.Stats["PresenceRadius"] != 4.4 {
		t.Fatal(target, r.Stats)
	}
	damage := native.SkillDamage{Target: target}
	if withExposure(damage, 12).Target.Resist["Cold"] != 25 || withExposure(damage, 20).Target.Resist["Cold"] != 20 {
		t.Fatal("Восприимчивость не должна суммироваться")
	}
}

func TestTriggeredDamagePerAttempt(t *testing.T) {
	for _, id := range []string{arcticID, dartID, "herald"} {
		s := map[string]float64{"ColdAverage": 80, "AverageDamage": 80, "HitChance": 50}
		if id == "herald" {
			s["HeraldHits"] = 0
		}
		target := native.Target{HitsPerUse: 3, Resist: map[string]float64{"Cold": 25}}
		g := damageGroup{id: id, damage: native.SkillDamage{Stats: s, Target: target}}
		g.triggerAttempt()
		if s["DamagePerAttempt"] != 30 || g.damage.Target.HitsPerUse != 3 || s["AverageDamage"] != 80 {
			t.Fatal(id, s)
		}
		if _, ok := s["DirectHitDPS"]; ok {
			t.Fatal("Частота срабатываний не задана")
		}
	}
}

func TestReopenSnapshot82(t *testing.T) {
	const digest = "900fd5efb46dfb38db954a8ae02925f4d5e55e4053b172b2118015d13d02e1a0"
	if formulaRevision("82") != digest || !previousSnapshot(digest) || digest == revision() {
		t.Fatal("Не открывается проверенная редакция 82")
	}
}

func TestReopenSnapshot81(t *testing.T) {
	const digest = "675e06df4d76e6e3dd3a32ae0a2df85e659ac057e814800f51b3646a0ae7f70e"
	if revision() == digest || formulaRevision("81") != digest || !previousSnapshot(digest) || previousSnapshot("0"+digest[1:]) {
		t.Fatal("Нужно различать проверенный снимок 81, текущий расчёт и неизвестные редакции")
	}
}

func TestReopenBuildFromEngine7141(t *testing.T) {
	const old = "a67130c0a9fdf7d8336d5fe43dd991073be5aa156c235822a27ded2f71720c11"
	for _, rev := range []string{old, "0" + old[1:]} {
		doc, err := build.Parse([]byte(`<PathOfBuilding2><Build level="90" className="Witch" dataRevision="` + rev + `"/></PathOfBuilding2>`))
		if err != nil {
			t.Fatal(err)
		}
		err = checkVersion(doc, "1.0.0", "1.0.0", revision())
		if (err == nil) != (rev == old) || doc.DataRevision() != rev {
			t.Fatalf("Ошибка проверки редакции %s, исходная сборка должна сохраниться. %v", rev, err)
		}
	}
}
