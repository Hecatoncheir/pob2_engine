package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func infiltrator(m *build.Model, nodes ...int) {
	m.Class, m.Ascendancy, m.AscendancyID, m.Nodes = "Shadow", "Infiltrator", 2, nodes
}

func TestPresenceBeforeAndAfterHit(t *testing.T) {
	w, m := trapModel(t, "FreezingTrap")
	infiltrator(&m, 27091)
	delete(m.Config, "hitChance")
	delete(m.Config, "critChance")
	m.Items[0].Raw += "\nGrants Skill: Level 13 Heart of Ice\nBlind Chilled Enemies on Hit"
	m.Config["freezeThreshold"] = build.ConfigValue{Value: "1000"}
	m.Config["presenceDistance"] = build.ConfigValue{Value: "4"}
	m.Config["enemyBaseCrit"] = build.ConfigValue{Value: "10"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"HeartOfIceLevel": 13, "EffectiveFreezeThreshold": 840, "EnemyCritChance": 7, "StolenSight": 1, "OpeningCritChance": 10, "CritChance": 13})
	if r.Stats["OpeningHitChance"] >= r.Stats["HitChance"] {
		t.Fatal("Первый удар получил бонус заранее")
	}
	m.Config["presenceDistance"] = build.ConfigValue{Value: "4.01"}
	outside := modelResult(t, w, m)
	checkValues(t, outside, map[string]float64{"EffectiveFreezeThreshold": 1000, "EnemyCritChance": 10, "CritChance": 10, "HitChance": r.Stats["OpeningHitChance"]})
	delete(m.Config, "presenceDistance")
	m.Groups = append(m.Groups, build.Group{Gems: []build.Gem{{ID: heartID, Level: 13, Enabled: true}}})
	checkValues(t, modelResult(t, w, m), map[string]float64{"EffectiveFreezeThreshold": 1000, "EnemyCritChance": 10})
}

func TestTrapRefundAndWither(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap")
	infiltrator(&m, 29726, 52245, 63064)
	m.Config["trapKillsPerSecond"] = build.ConfigValue{Value: "2"}
	m.Config["trapAilmentsPerKill"] = build.ConfigValue{Value: "5"}
	m.Config["selfWitheredStacks"] = build.ConfigValue{Value: "10"}
	m.Config["incomingDot"] = build.ConfigValue{Value: "100"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"TrapRefundChance": 50, "Group1Uses": 4, "TrapUsesRecovered": 2, "IncomingDotAfterWither": 125})
	m.Config["inStealth"] = build.ConfigValue{Value: "true"}
	m.Config["trapAilmentsPerKill"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"MovementSpeedPct": r.Stats["MovementSpeedPct"] + 6, "Group1Uses": 3, "TrapUsesRecovered": 0})
}

func TestDartsRequireGrantAndRespectExclusion(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap", "AscendancyDartTraps")
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group2Uses": 0, "FullHitDPS": 105})
	infiltrator(&m, 38263)
	m.Groups[1].ExcludeFromDPS = true
	checkValues(t, modelResult(t, w, m), map[string]float64{"AvailableDartTriggers": 3, "FullHitDPS": 105})
	m.Groups[1].ExcludeFromDPS = false
	m.Groups[1].Gems = append(m.Groups[1].Gems, build.Gem{ID: "Metadata/Items/Gem/SupportGemCullingStrikeTwo", Level: 1, Enabled: true})
	m.Config["enemyRare"] = build.ConfigValue{Value: "true"}
	m.Config["enemyLifePct"] = build.ConfigValue{Value: "12"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"DartTriggers": 3, "MaimSlowPct": 30, "MaimUptimePct": 75, "CullThresholdPct": 12, "CullAtSeconds": .5})
	m.Config["enemyUnique"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"CullThresholdPct": 6})
	if r.Stats["CullAtSeconds"] != 0 {
		t.Fatal("Превышен порог добивания")
	}
}

func TestImpaleOrderAndLimit(t *testing.T) {
	var p impaleEvents
	p.add(10, clientmeta.Hazards().ImpaleLimit)
	p.add(20, 1)
	p.poisonUntil = 1
	if dmg, n := p.take(0, 2); dmg != 36 || n != 2 {
		t.Fatalf("Проколы с ядом %g, %d", dmg, n)
	}
	if dmg, n := p.take(1, 100); dmg != 180 || n != 18 {
		t.Fatalf("Оставшиеся проколы %g, %d", dmg, n)
	}
}

func TestImpaleFragments(t *testing.T) {
	w, m := trapModel(t, "ShrapnelTrap", "FreezingTrap")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ImpalesExtracted": 2, "IceFragmentHits": 0})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"IceFragmentHits": 2})
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	r = modelResult(t, w, m)
	if r.Stats["ImpalesApplied"] != 0 || r.Stats["FullDPS"] != 0 {
		t.Fatal("Промах наложил прокол")
	}
}

func TestElectricTrapUses(t *testing.T) {
	w, m := trapModel(t, "ElectrocutionTrap")
	infiltrator(&m, 55114)
	m.Config["enemyRare"] = build.ConfigValue{Value: "true"}
	m.Config["electrocutionThreshold"] = build.ConfigValue{Value: "1"}
	m.Config["electrocuteConsumeRate"] = build.ConfigValue{Value: "2"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ElectrocuteUses": 3, "FreezeUses": 3, "Electrocutions": 1, "ElectrocutionsConsumed": 3})
}

func TestFireDetonator(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap", "Fireball")
	infiltrator(&m, 52001)
	w.Gems[len(w.Gems)-1].Damage = map[int][]any{1: {"fire", 10.0, 20.0}}
	m.Config["castSeconds"] = build.ConfigValue{Value: "0.5"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3"}
	m.Config["igniteChance"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	if r.Stats["FireDetonations"] <= 0 || r.Stats["FireDetonations"] > r.Stats["Group1Uses"] {
		t.Fatalf("Сработало %v из %v", r.Stats["FireDetonations"], r.Stats["Group1Uses"])
	}
	checkValues(t, r, map[string]float64{"Group1LinkedHitDPS": r.Stats["FireDetonations"] * 70 * 1.2 / 3})
	m.Config["igniteChance"] = build.ConfigValue{Value: "100"}
	r = modelResult(t, w, m)
	n := r.Stats["FireDetonations"]
	if n <= 1 {
		t.Fatal("нужны повторные активации")
	}
	checkValues(t, r, map[string]float64{"FireExplosions": n - 1, "Group1LinkedHitDPS": (n*70 + (n-1)*80) * 1.2 / 3})
}

func TestTrapArmingWindow(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3"}
	m.Config["trapDelay"] = build.ConfigValue{Value: "4"}
	r := modelResult(t, w, m)
	if r.Stats["Group1Uses"] <= 0 {
		t.Fatal("не выполнено ни одного броска")
	}
	checkValues(t, r, map[string]float64{"TrapsWaiting": r.Stats["Group1Uses"], "TrapsTriggered": 0, "FullDPS": 0})
	m.Config["trapLifetime"] = build.ConfigValue{Value: "0.1"}
	r = modelResult(t, w, m)
	if r.Stats["TrapsExpired"] == 0 || r.Stats["TrapsExpired"]+r.Stats["TrapsWaiting"] != r.Stats["Group1Uses"] {
		t.Fatal("неверный срок жизни ловушки")
	}
	m.Config["trapDelay"] = build.ConfigValue{Value: "0.05"}
	r = modelResult(t, w, m)
	if r.Stats["TrapsTriggered"] == 0 || r.Stats["FullDPS"] == 0 || r.Stats["TrapsExpired"] != 0 {
		t.Fatal("ловушка не успела сработать")
	}
}

func TestIgnitionHistory(t *testing.T) {
	h := hazardState{burns: []burnWindow{{3, .5}, {2, .25}}}
	if h.ignition(1) != .625 || h.ignition(2) != .5 || h.ignition(3) != 0 {
		t.Fatal("неверное объединение поджогов")
	}
}

func TestMinionExpiresBeforeSpecial(t *testing.T) {
	g := minionAgainstChangingArmour()
	g.damage.Stats["MinionLifetime"] = 0.5
	a := specialAttack{group: g, rule: clientmeta.Special{Kind: "boneshatter", CooldownMS: 1000, Hit: 10000}}
	a.finish(map[string]float64{}, 4)
	if a.count != 0 || a.total.hits <= 0 || a.total.hits != g.basicMinionDPS(4, .5, 0).hits {
		t.Fatal("атака после гибели приспешника")
	}
}

func TestGearHeartWithoutTraps(t *testing.T) {
	w, m := perforateModel(t)
	m.Items[0].Raw += "\nДарует умение: Ледяное сердце 13-го уровня\nGrants Skill: Level 1 Heart of Ice"
	m.Config["freezeThreshold"] = build.ConfigValue{Value: "1000"}
	m.Config["presenceDistance"] = build.ConfigValue{Value: "4"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"HeartOfIceLevel": 13, "EffectiveFreezeThreshold": 840, "ChilledTarget": 1})
	for k, v := range map[string]string{"enemyChilled": "false", "presenceDistance": "4.01"} {
		m.Config[k] = build.ConfigValue{Value: v}
		checkValues(t, modelResult(t, w, m), map[string]float64{"EffectiveFreezeThreshold": 1000})
		delete(m.Config, k)
	}
}
