package engine

import (
	"math"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestKineticOverloadRequiresBlockedHit(t *testing.T) {
	w, m, _ := boltBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Groups[0].Gems[0].Quality = 0
	m.Config = map[string]build.ConfigValue{
		"incomingInterval": {Value: "1"}, "physicalHit": {Value: "20"},
		"supportChannelSeconds": {Value: "2"}, "rotationSeconds": {Value: "5"},
		"enemyArmour": {Value: "0"}, "hitChance": {Value: "100"},
	}
	blocked := modelResult(t, w, m)
	if blocked.Stats["KineticBlocks"] <= 0 || blocked.Stats["KineticBlasts"] <= 0 || blocked.Stats["FullDPS"] <= 0 {
		t.Fatalf("Нет блока и волны: %+v; %v", blocked.Stats, blocked.Issues)
	}
	missingStun := false
	for _, issue := range blocked.Issues {
		missingStun = missingStun || issue.Path == "config.guardStunSeconds" && issue.Code == "missing"
	}
	if missingStun {
		t.Fatal("Базовая длительность известна из Character.ot")
	}
	checkValues(t, blocked, map[string]float64{"SecondaryRadius": 30, "StunBuildupPct": 400})
	m.Groups[0].Gems[0].Quality = 20
	quality := modelResult(t, w, m)
	checkValues(t, quality, map[string]float64{"SecondaryRadius": 30 * math.Sqrt(1.2)})
	m.Groups[0].Gems[0].Quality = 0
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	alwaysHit := modelResult(t, w, m)
	if alwaysHit.Stats["HitChance"] != 100 || alwaysHit.Stats["FullDPS"] != blocked.Stats["FullDPS"] {
		t.Fatal("Не учтён global_always_hit", alwaysHit.Stats["HitChance"], alwaysHit.Stats["FullDPS"])
	}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["unblockable"] = build.ConfigValue{Value: "true"}
	unblockable := modelResult(t, w, m)
	if unblockable.Stats["KineticBlocks"] != 0 || unblockable.Stats["KineticBlasts"] != 0 || unblockable.Stats["FullDPS"] != 0 {
		t.Fatal("Неблокируемый удар вызвал волну", unblockable.Stats)
	}
	delete(m.Config, "unblockable")
	delete(m.Config, "incomingInterval")
	empty := modelResult(t, w, m)
	if empty.Stats["KineticBlocks"] != 0 || empty.Stats["KineticBlasts"] != 0 || empty.Stats["FullDPS"] != 0 {
		t.Fatal("Волна без блока", empty.Stats)
	}
}

func TestKineticWindowAndStunBuildup(t *testing.T) {
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	p := clientmeta.Actions(id)[0].Root.Parts[0]
	k := &kineticOverload{
		guard:  activeGuardState{threshold: 100, projectile: true},
		window: p.Value(10, "raise_shield_base_retaliation_duration_ms") / 1000,
		more:   p.Value(10, "damage_+%_final_per_5%_heavy_stun_threshold_buildup"),
		reach:  p.Value(10, "active_skill_base_secondary_area_of_effect_radius") / 10,
	}
	s := map[string]float64{"EstimatedHitTaken": 20}
	g := &damageGroup{kinetic: k, damage: native.SkillDamage{Stats: map[string]float64{}}}
	f := fight{now: 2}
	f.gems.stats = map[string]float64{}
	if _, ok := f.kineticFactor(g); ok {
		t.Fatal("Волна без блока")
	}
	k.begin()
	k.block(1, s)
	// 20% накопления: четыре ступени по 10%, до 1 секунды после блока.
	if factor, ok := f.kineticFactor(g); !ok || math.Abs(factor-1.4) > 1e-9 {
		t.Fatalf("Первый блок: множитель %g, готовность %v", factor, ok)
	}
	if _, ok := f.kineticFactor(g); ok {
		t.Fatal("Один блок повторно запустил волну")
	}
	k.begin()
	k.block(1, s)
	// Ещё один такой блок: 40% накопления и 80% дополнительного урона.
	if factor, ok := f.kineticFactor(g); !ok || math.Abs(factor-1.8) > 1e-9 {
		t.Fatalf("Второй блок: множитель %g, готовность %v", factor, ok)
	}
	k.begin()
	k.block(1, s)
	f.now = 2.001
	if _, ok := f.kineticFactor(g); ok {
		t.Fatal("Волна после истечения окна")
	}
}

func TestKineticHeavyStunInterrupts(t *testing.T) {
	k := &kineticOverload{guard: activeGuardState{threshold: 100, projectile: true}, window: 1, more: 10}
	s := map[string]float64{"EstimatedHitTaken": 100}
	k.begin()
	k.block(1, s)
	g := &damageGroup{kinetic: k, damage: native.SkillDamage{Stats: map[string]float64{}}}
	f := fight{now: 1}
	f.gems.stats = map[string]float64{}
	if !k.interrupted || s["GuardHeavyStuns"] != 1 {
		t.Fatal("Не учтено тяжёлое оглушение", s)
	}
	if _, ok := f.kineticFactor(g); ok {
		t.Fatal("Волна после прерывания")
	}
	k.interrupted = false
	k.guard.threshold = 0
	if _, ok := f.kineticFactor(g); ok {
		t.Fatal("Урон волны без известного порога оглушения")
	}
}

func TestKineticOverloadExpiredBlock(t *testing.T) {
	w, m, _ := boltBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Config = map[string]build.ConfigValue{
		"incomingInterval": {Value: "3"}, "physicalHit": {Value: "20"},
		"supportChannelSeconds": {Value: "5"}, "rotationSeconds": {Value: "5.1"},
		"enemyArmour": {Value: "0"}, "hitChance": {Value: "100"},
	}
	r := modelResult(t, w, m)
	if r.Stats["KineticBlocks"] != 1 || r.Stats["KineticBlasts"] != 0 || r.Stats["FullDPS"] != 0 {
		t.Fatalf("Удар вне окна: блоки %v, волны %v, DPS %v, предупреждения %v", r.Stats["KineticBlocks"], r.Stats["KineticBlasts"], r.Stats["FullDPS"], r.Issues)
	}
}

func TestKineticOverloadBuildupChangesDamage(t *testing.T) {
	w, m, _ := boltBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Config = map[string]build.ConfigValue{
		"incomingInterval": {Value: "1"}, "physicalHit": {Value: "20"},
		"supportChannelSeconds": {Value: "1.1"}, "rotationSeconds": {Value: "1.2"},
		"enemyArmour": {Value: "0"}, "hitChance": {Value: "100"},
	}
	low := modelResult(t, w, m)
	m.Config["physicalHit"] = build.ConfigValue{Value: "80"}
	high := modelResult(t, w, m)
	if low.Stats["KineticBlasts"] != 1 || high.Stats["KineticBlasts"] != 1 || high.Stats["KineticLastDamageMorePct"] <= low.Stats["KineticLastDamageMorePct"] || high.Stats["FullDPS"] <= low.Stats["FullDPS"] {
		t.Fatalf("Накопление: мало (%v, %v, %v), много (%v, %v, %v)", low.Stats["KineticBlasts"], low.Stats["KineticLastDamageMorePct"], low.Stats["FullDPS"], high.Stats["KineticBlasts"], high.Stats["KineticLastDamageMorePct"], high.Stats["FullDPS"])
	}
}

func TestKineticOverloadRequiresCrossbow(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	r := modelResult(t, w, m)
	for _, issue := range r.Issues {
		if strings.Contains(issue.Message, "требуется самострел") {
			return
		}
	}
	t.Fatal("При булаве не показано требование самострела", r.Issues)
}

func TestKineticOverloadHeavyStunThreshold(t *testing.T) {
	g := damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"KineticOverload": 1, "StunThreshold": 100}}}
	g.damage.Mods.Add("HeavyStunThresholdAction", modifier.More, 50, "test")
	r := calculation.Result{Stats: map[string]float64{}}
	g.prepareKineticOverload(build.Model{}, &r)
	if g.kinetic.guard.threshold != 150 {
		t.Fatalf("Порог при действии = %v, ожидался 150", g.kinetic.guard.threshold)
	}
}

func TestKineticInterruptEndsChannelAndWaitsForRecovery(t *testing.T) {
	w, m, _ := boltBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Config = map[string]build.ConfigValue{
		"incomingInterval": {Value: "1"}, "physicalHit": {Value: "500"},
		"supportChannelSeconds": {Value: "2"}, "guardStunSeconds": {Value: "0.4"},
		"rotationSeconds": {Value: "2.5"}, "enemyArmour": {Value: "0"},
	}
	r := modelResult(t, w, m)
	if r.Stats["KineticInterruptions"] < 2 || r.Stats["KineticBlocks"] < 2 || r.Stats["KineticBlasts"] != 0 {
		t.Fatalf("Прерывания %g, блоки %g, волны %g", r.Stats["KineticInterruptions"], r.Stats["KineticBlocks"], r.Stats["KineticBlasts"])
	}
	m.Config["guardStunSeconds"] = build.ConfigValue{Value: "2"}
	long := modelResult(t, w, m)
	if long.Stats["KineticInterruptions"] != 1 || long.Stats["KineticBlocks"] != 1 || long.Stats["KineticBlasts"] != 0 {
		t.Fatalf("Не выдержано время оглушения: прерывания %g, блоки %g", long.Stats["KineticInterruptions"], long.Stats["KineticBlocks"])
	}
	if long.Stats["RotationLifeRemaining"] <= 0 {
		t.Fatal("Проверку восстановления прервала гибель персонажа")
	}
}

func TestKineticColdHitDoesNotBuildHeavyStun(t *testing.T) {
	h := activeGuardState{threshold: 1000, projectile: true}
	s := map[string]float64{"EstimatedHitTaken": 100, "EstimatedColdHitTaken": 100}
	if h.heavyStun(s, 1) || s["GuardStunBuildupPct"] != 0 {
		t.Fatal("Холодный урон ошибочно накопил тяжёлое оглушение", s)
	}
	s["EstimatedColdHitTaken"] = 40
	s["EstimatedPhysicalHitTaken"] = 60
	h.heavyStun(s, 2)
	// 60 физического урона: 100% more от монстра, порог 1000.
	if math.Abs(s["GuardStunBuildupPct"]-12) > 1e-9 {
		t.Fatal("Неверно учтена физическая часть смешанного удара", s)
	}
}

func TestKineticColdBlockWithoutStunBuildup(t *testing.T) {
	w, m, _ := boltBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Config = map[string]build.ConfigValue{
		"incomingInterval": {Value: "1"}, "coldHit": {Value: "100"},
		"supportChannelSeconds": {Value: "1.1"}, "rotationSeconds": {Value: "1.2"},
		"guardStunSeconds": {Value: "1"}, "enemyArmour": {Value: "0"},
	}
	r := modelResult(t, w, m)
	if r.Stats["KineticBlocks"] != 1 || r.Stats["KineticBlasts"] != 1 || r.Stats["GuardStunBuildupPct"] != 0 || r.Stats["KineticLastDamageMorePct"] != 0 {
		t.Fatal("Холодный удар должен блокироваться без накопления оглушения", r.Stats)
	}
}

func TestKineticOverloadConeReach(t *testing.T) {
	w, m, _ := boltBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Groups[0].Gems[0].Quality = 0
	m.Config = map[string]build.ConfigValue{
		"incomingInterval": {Value: "1"}, "physicalHit": {Value: "20"},
		"supportChannelSeconds": {Value: "1.1"}, "guardStunSeconds": {Value: "1"},
		"rotationSeconds": {Value: "1.2"}, "enemyArmour": {Value: "0"},
		"enemyDistance": {Value: "3"},
	}
	at := modelResult(t, w, m)
	if at.Stats["KineticBlasts"] != 1 || at.Stats["FullDPS"] <= 0 {
		t.Fatal("Граница конуса должна достигать цели", at.Stats)
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3.01"}
	outside := modelResult(t, w, m)
	if outside.Stats["KineticBlasts"] != 1 || outside.Stats["FullDPS"] != 0 || outside.Stats["KineticOutOfRange"] != 1 {
		t.Fatal("Волна не должна попадать за пределами конуса", outside.Stats)
	}
	m.Groups[0].Gems[0].Quality = 20
	enlarged := modelResult(t, w, m)
	if enlarged.Stats["KineticBlasts"] != 1 || enlarged.Stats["FullDPS"] <= 0 || enlarged.Stats["KineticOutOfRange"] != 0 {
		t.Fatal("Качество должно увеличить дальность конуса", enlarged.Stats)
	}
}

func TestKineticDefaultPlayerStunDuration(t *testing.T) {
	w, m, _ := boltBuild(t)
	const id = "Metadata/Items/Gems/SkillGemKineticOverload"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Config = map[string]build.ConfigValue{
		"incomingInterval": {Value: "1"}, "physicalHit": {Value: "500"},
		"supportChannelSeconds": {Value: "2"}, "rotationSeconds": {Value: "2.5"},
		"enemyArmour": {Value: "0"},
	}
	r := modelResult(t, w, m)
	// Character.ot: base_heavy_stun_duration_ms = 3000.
	if r.Stats["KineticInterruptions"] != 1 || r.Stats["KineticBlocks"] != 1 {
		t.Fatalf("Базовая длительность: прерывания %g, блоки %g", r.Stats["KineticInterruptions"], r.Stats["KineticBlocks"])
	}
	for _, issue := range r.Issues {
		if issue.Code == "missing" && issue.Path == "config.guardStunSeconds" {
			t.Fatal("Длительность известна из Character.ot", issue)
		}
	}
}

func TestKineticStunRecoveryAndOverride(t *testing.T) {
	makeGroup := func() damageGroup {
		return damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"KineticOverload": 1, "StunThreshold": 100, "SecondaryRadius": 30}}}
	}
	base := makeGroup()
	r := calculation.Result{Stats: map[string]float64{}}
	base.prepareKineticOverload(build.Model{}, &r)
	if base.kinetic.guard.stunPeriod != 3 {
		t.Fatalf("Базовая длительность = %g с", base.kinetic.guard.stunPeriod)
	}
	faster := makeGroup()
	faster.damage.Mods.Add("StunRecovery", modifier.Increase, 100, "test")
	faster.prepareKineticOverload(build.Model{}, &r)
	if faster.kinetic.guard.stunPeriod != 1.5 {
		t.Fatalf("При +100%% восстановления = %g с", faster.kinetic.guard.stunPeriod)
	}
	override := makeGroup()
	override.damage.Mods.Add("StunRecovery", modifier.Increase, 100, "test")
	m := build.Model{Config: map[string]build.ConfigValue{"guardStunSeconds": {Value: "0.4"}}}
	override.prepareKineticOverload(m, &r)
	if override.kinetic.guard.stunPeriod != .4 {
		t.Fatalf("Явное условие = %g с", override.kinetic.guard.stunPeriod)
	}
	stopped := makeGroup()
	stopped.damage.Mods.Add("StunRecovery", modifier.Increase, -100, "test")
	stopped.prepareKineticOverload(build.Model{}, &r)
	if !math.IsInf(stopped.kinetic.guard.stunPeriod, 1) {
		t.Fatal("При нулевой скорости восстановление не должно завершиться")
	}
}

func TestActiveGuardDefaultStunDuration(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"StunThreshold": 100}}
	g := &damageGroup{damage: native.SkillDamage{Stats: map[string]float64{}}}
	g.damage.Mods.Add("StunRecovery", modifier.Increase, 100, "test")
	v := &grantedClock{action: clientmeta.Action{ID: "ShieldBlockPlayer"}, hit: g}
	p := rotationPlan{fight: &fight{}}
	p.addGuard(build.Model{}, &r, v)
	if p.fight.gems.guard.stunPeriod != 1.5 {
		t.Fatalf("Общий активный блок: длительность = %g с, ожидалось 1,5 с", p.fight.gems.guard.stunPeriod)
	}
}

func TestKineticConeAndRest(t *testing.T) {
	s := map[string]float64{"GuardStunBuildupPct": 60}
	k := kineticOverload{end: 1, delay: 2, decay: 50, halfAngle: 30, reach: 3, distance: 2, window: 1}
	k.rest(3, s)
	if s["GuardStunBuildupPct"] != 60 {
		t.Fatal(s)
	}
	k.rest(3.5, s)
	if s["GuardStunBuildupPct"] != 35 {
		t.Fatal(s)
	}
	k.guard.threshold = 100
	f := fight{}
	f.gems.stats = s
	for _, angle := range []float64{0, 30, 30.001} {
		k.blocked = true
		k.angle = angle
		_, ok := f.kineticFactor(&damageGroup{kinetic: &k})
		if ok != (angle <= 30) {
			t.Fatal(angle, ok)
		}
	}
}

func TestKineticStunEnergy(t *testing.T) {
	w, m, _ := boltBuild(t)
	const wave = "Metadata/Items/Gems/SkillGemKineticOverload"
	const meta = "Metadata/Items/Gems/SkillGemCastOnMeleeStun"
	const spell = "Metadata/Items/Gem/SkillGemFireball"
	spells, _ := rotationModel(t)
	w.Gems = append(spells.Gems, gem{ID: wave}, gem{ID: meta})
	m.Groups = []build.Group{boltGroup(wave), boltGroup(meta)}
	m.Groups[1].Gems = []build.Gem{{ID: meta, Level: 8, Enabled: true}, {ID: spell, Level: 10, Enabled: true}}
	m.Config = map[string]build.ConfigValue{
		"campaignSpirit": {Value: "100"}, "enemyPower": {Value: "20"},
		"incomingInterval": {Value: "1"}, "physicalHit": {Value: "20"},
		"supportChannelSeconds": {Value: "1.1"}, "rotationSeconds": {Value: "3.5"},
	}
	for _, level := range []int{10, 15} {
		m.Groups[0].Gems[0] = build.Gem{ID: wave, Enabled: true, Level: level}
		checkValues(t, modelResult(t, w, m), map[string]float64{"KineticBlasts": 3, "KineticLightStuns": 3, "TriggerEnergyGained": 120, "TriggeredCasts": 1})
	}
	for _, tc := range []struct {
		key, value    string
		light, energy float64
	}{
		{"kineticTargetAngle", "31", 0, 0}, {"enemyLightStunImmune", "true", 0, 0},
		{"enemyHeavyStunned", "true", 0, 0}, {"enemyHeavyStunThreshold", "1", 0, 600},
		{"triggerEnergyRate", "0", 3, 0}, {"meleeStunsPerSecond", "0", 3, 0},
		{"meleeHeavyStunsPerSecond", "0", 3, 120}, {"unblockable", "true", 0, 0},
	} {
		m.Config[tc.key] = build.ConfigValue{Value: tc.value}
		r := modelResult(t, w, m)
		if r.Stats["KineticLightStuns"] != tc.light || math.Abs(r.Stats["TriggerEnergyGained"]-tc.energy) > 1e-8 {
			t.Errorf("%s: оглушения %g, энергия %g", tc.key, r.Stats["KineticLightStuns"], r.Stats["TriggerEnergyGained"])
		}
		delete(m.Config, tc.key)
	}
}

func TestLightStunRestrictions(t *testing.T) {
	stats := map[string]float64{"AlwaysLightStun": 1}
	g := &damageGroup{damage: native.SkillDamage{Stats: stats}}
	f := fight{}
	f.gems.stats = map[string]float64{}
	for _, key := range []string{"CannotStun", "CanPin"} {
		stats[key] = 1
		f.stunOnHit(g)
		delete(stats, key)
	}
	stats["HitChance"] = 0
	f.stunOnHit(g)
	stats["HitChance"] = 100
	f.stunOnHit(g)
	if f.gems.stats["EnemyLightStuns"] != 1 {
		t.Fatal(f.gems.stats)
	}
}
