package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func guardBuild(t *testing.T, id string) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems[0].ID = id
	w.Items = append(w.Items, baseItem{Name: "Hardwood Targe", Slots: []string{"Weapon 2"}, Defence: [3]float64{10, 7, 0}, Item: clientmeta.Item{ID: "Metadata/Items/Armours/Shields/FourShieldStrDex1"}})
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Hardwood Targe"})
	m.Slots["Weapon 2"] = 3
	for k, v := range map[string]string{"rotationSeconds": "4", "enemyDistance": "0.5", "physicalHit": "20", "incomingInterval": "1", "enemyArmour": "0"} {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	return w, m
}

func TestGuardIncoming(t *testing.T) {
	w, m := guardBuild(t, "Metadata/Items/Gem/SkillGemParry")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ActiveBlocks": 4, "GuardRetaliations": 4, "ParriedDuration": 2, "ParriedDamageTakenMorePct": 50, "GuardHitAverage": 13.11975})
	if r.Stats["FullDPS"] <= 0 || r.Stats["IncomingLifeLost"] != 0 {
		t.Fatal("Успешное парирование должно блокировать урон и выполнять ответ")
	}
	m.Config["guardReadyPct"] = build.ConfigValue{Value: "50"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ActiveBlocks": 2, "GuardRetaliations": 2, "IncomingHits": 2})
	if r.Stats["IncomingLifeLost"] <= 0 {
		t.Fatal("Не учтены удары вне окна блока")
	}
}

func TestGuardRangeAndTiming(t *testing.T) {
	w, m := guardBuild(t, "Metadata/Items/Gem/SkillGemParry")
	m.Config["enemyDistance"] = build.ConfigValue{Value: "1.2"}
	if modelResult(t, w, m).Stats["FullDPS"] > 0 {
		t.Fatal("Удар вне радиуса парирования")
	}
	m.Config["guardProjectile"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"GuardRetaliations": 4, "GuardRangeMetres": 1.5})
	m.Config["unblockable"] = build.ConfigValue{Value: "true"}
	if modelResult(t, w, m).Stats["GuardRetaliations"] > 0 {
		t.Fatal("Нельзя парировать неблокируемый удар")
	}
	delete(m.Config, "unblockable")
	delete(m.Config, "incomingInterval")
	if modelResult(t, w, m).Stats["FullDPS"] > 0 {
		t.Fatal("Ответ без атаки")
	}
}

func TestGuardStun(t *testing.T) {
	h := activeGuardState{threshold: 532, stunPeriod: 3}
	s := map[string]float64{"EstimatedHitTaken": 200, "EstimatedPhysicalHitTaken": 200, "EvadeChance": 50}
	if h.heavyStun(s, 1) || !h.heavyStun(s, 2) || h.stunnedUntil != 5 || s["GuardHeavyStuns"] != 1 {
		t.Fatal(s)
	}
}

func TestShieldChannelAndCollision(t *testing.T) {
	w, m := guardBuild(t, "Metadata/Items/Gems/SkillGemShieldCharge")
	normal := modelResult(t, w, m)
	checkValues(t, normal, map[string]float64{"Group1Uses": 3, "ChannelBlocks": 4, "Group1Followups": 3, "BaseAttackCritChance": 5, "CritChance": 4, "ManaCost": 26})
	m.Config["shieldCollisionMiss"] = build.ConfigValue{Value: "true"}
	cone := modelResult(t, w, m)
	delete(m.Config, "shieldCollisionMiss")
	m.Config["shieldChargeDistancePct"] = build.ConfigValue{Value: "100"}
	charged := modelResult(t, w, m)
	if cone.Stats["FullDPS"] <= 0 || cone.Stats["FullDPS"] >= normal.Stats["FullDPS"] || normal.Stats["FullDPS"] >= charged.Stats["FullDPS"] {
		t.Fatal("Не разделены конус, контакт и разгон")
	}
}
func TestShieldThrowReturn(t *testing.T) {
	w, m := guardBuild(t, "Metadata/Items/Gems/SkillGemShieldThrowParryDash")
	before := modelResult(t, w, m)
	checkValues(t, before, map[string]float64{"ShieldFlightSeconds": .85, "DazeChance": 100, "ManaCost": 20, "BaseAttackCritChance": 5, "CritChance": 4})
	m.Config["shieldReturnHit"] = build.ConfigValue{Value: "true"}
	after := modelResult(t, w, m)
	if after.Stats["FullDPS"] <= before.Stats["FullDPS"] || after.Stats["Group1Uses"] != before.Stats["Group1Uses"] {
		t.Fatal("Возврат щита не требует отдельной оплаты")
	}
}
func TestShieldPulses(t *testing.T) {
	w, m := guardBuild(t, "Metadata/Items/Gem/SkillGemResonatingShield")
	m.Config["enemyArmour"] = build.ConfigValue{Value: "100"}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 5, "ChannelBlocks": 4, "ManaCost": 16, "ArmourBreakCount": 1, "FirstArmourBreakSeconds": 1.6})
}
