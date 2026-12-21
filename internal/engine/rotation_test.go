package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

// Из снимка client-data.json берём только записи, нужные этим сценариям.
func rotationModel(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := supportModel(t)
	w.Gems = append(w.Gems,
		gem{ID: "Metadata/Items/Gems/SkillGemRaiseZombie"},
		gem{ID: "Metadata/Items/Gems/SkillGemSkeletalReaver"},
		gem{ID: "Metadata/Items/Gem/SkillGemFireball", Damage: map[int][]any{10: {"fire", 66.0, 99.0}}},
		gem{ID: "Metadata/Items/Gems/SkillGemFrostBomb", Damage: map[int][]any{10: {"cold", 57.0, 86.0}}},
	)
	return w, m
}

func rotationGem(id string, level int) build.Gem {
	if id == "SkillGemBonestorm" || id == "SkillGemFireball" || id == "SupportGemEnergyRetention" || id == "SupportGemBreakEndurance" {
		return build.Gem{ID: "Metadata/Items/Gem/" + id, Level: level, Enabled: true}
	}
	return build.Gem{ID: "Metadata/Items/Gems/" + id, Level: level, Enabled: true}
}

func triggerGroup(id string) build.Group {
	return build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGem"+id, 1), rotationGem("SkillGemFrostbolt", 10)}}
}

// Десять критических попаданий дают 200 энергии. Вложенное попадание
// наносит 94 × 0,8 урона и само по себе не пополняет шкалу.
func TestRotationReference(t *testing.T) {
	var ref struct {
		Client, Tree, Formula, Class string
		Level                        int
		Conditions                   map[string]string
		Expected                     map[string]float64
	}
	raw, err := os.ReadFile("../../testdata/native/rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	w, m := rotationModel(t)
	v := LeagueVersion()
	if v.Client != ref.Client || v.Tree != ref.Tree || formulaVersion != ref.Formula || m.Class != ref.Class || m.Level != ref.Level {
		t.Fatal("Проверьте условия и данные примера", v)
	}
	m.Config = map[string]build.ConfigValue{}
	for k, value := range ref.Conditions {
		m.Config[k] = build.ConfigValue{Value: value}
	}
	m.Groups = append(m.Groups, triggerGroup("CastOnCritical"))
	checkValues(t, modelResult(t, w, m), ref.Expected)
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	checkWarning(t, r, "gem.2.spirit")
	checkValues(t, r, map[string]float64{"FullDPS": 117.5, "SpiritReservationDeficit": 100})
}

func TestEnergyAndCooldown(t *testing.T) {
	w, m := rotationModel(t)
	m.Config = map[string]build.ConfigValue{"triggerEnergyRate": {Value: "50"}, "campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "3"}}
	g := triggerGroup("CastOnShock")
	g.Gems = append(g.Gems, rotationGem("SupportGemEnergyRetention", 1))
	m.Groups[0] = g
	checkValues(t, modelResult(t, w, m), map[string]float64{"TriggerActivations": 2, "TriggerEnergyRemaining": 18, "RotationManaSpent": 40})
	g = triggerGroup("CastOnBlock")
	g.Gems[1] = rotationGem("SkillGemFrostBomb", 10)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
	m.Config["triggerEnergyRate"] = build.ConfigValue{Value: "100"}
	m.Groups[0] = g
	checkValues(t, modelResult(t, w, m), map[string]float64{"TriggerActivations": 7, "TriggerCooldownMisses": 6, "TriggeredCasts": 1, "RotationManaSpent": 34})
	m.Groups[0].Gems = append(g.Gems, rotationGem("SupportGemIngenuityTwo", 1))
	checkValues(t, modelResult(t, w, m), map[string]float64{"TriggerCooldownMisses": 5, "TriggeredCasts": 2, "RotationManaSpent": 88})
}

func TestRotationFreezeAndFire(t *testing.T) {
	w, m := rotationModel(t)
	m.Config = map[string]build.ConfigValue{"freezeThreshold": {Value: "100"}, "campaignSpirit": {Value: "100"}, "enemyPower": {Value: "8"}, "rotationSeconds": {Value: "8"}}
	m.Groups = append(m.Groups, triggerGroup("CastOnFreeze"))
	checkValues(t, modelResult(t, w, m), map[string]float64{"FreezeCount": 2, "FreezeUptimePct": 70, "TriggeredCasts": 2, "FullDPS": 78.96})
	m.Config["freezeRate"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"TriggeredCasts": 0, "FullDPS": 65.8})
	m.Groups = m.Groups[:1]
	m.Groups[0].Gems[0] = rotationGem("SkillGemFireball", 10)
	m.Config = map[string]build.ConfigValue{"enemyAilmentThreshold": {Value: "500"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FlammabilityPerAttempt": 3.531, "FlammabilityPct": 23.54, "RotationFlammabilityPct": 24.717})
}

func TestRotationBudgets(t *testing.T) {
	w, m := rotationModel(t)
	m.Config = map[string]build.ConfigValue{"initialMana": {Value: "0"}, "rotationSeconds": {Value: "3"}}
	r := modelResult(t, w, m)
	// Мана списывается при старте. Вторые чары начаты, но не попали за три секунды.
	checkValues(t, r, map[string]float64{"ResourceMisses": 0, "Group1Uses": 1, "Group1Unfinished": 1, "RotationManaSpent": 40, "FullDPS": 52.64 / 3})
	if r.Stats["ManaWaitSeconds"] <= 0 || r.Stats["RotationManaRemaining"] < 0 {
		t.Fatal("Пропущено время ожидания маны")
	}
	m.Groups[0].Gems = append(m.Groups[0].Gems, rotationGem("SupportGemLifetap", 1))
	m.Config["initialLife"] = build.ConfigValue{Value: "21"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"RotationManaSpent": 0, "RotationLifeSpent": 20, "RotationLifeRemaining": 1, "ResourceMisses": 3})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "121"}
	checkWarning(t, modelResult(t, w, m), "config.rotationSeconds")
}

func TestRotationSummons(t *testing.T) {
	w, m := rotationModel(t)
	m.Groups[0].Gems[0] = rotationGem("SkillGemRaiseZombie", 10)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MinionLevel": 20, "MinionBaseHit": 37, "MinionDPS": 7.77, "SummonedAttacks": 7, "FullMinionDPS": 37 * 1.05 * .25 * 7 / 10, "RotationManaSpent": 35})
	if r.Stats["MinionTravelSeconds"] != 0 {
		t.Fatal("Неожиданная задержка до первого удара")
	}
	m.Config = map[string]build.ConfigValue{"minionCount": {Value: "3"}, "empoweredZombies": {Value: "1"}, "initialMana": {Value: "0"}, "rotationSeconds": {Value: "20"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 1, "ResourceMisses": 4, "RotationManaSpent": 35, "SummonedAttacks": 39, "FullDPS": 37 * 1.05 * .25 * 4.55 * 13 / 20})
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	m.Groups[0].Gems = []build.Gem{rotationGem("SkillGemSkeletalReaver", 10), rotationGem("SupportGemMeatShield", 1)}
	checkValues(t, modelResult(t, w, m), map[string]float64{"SpiritReserved": 99, "RotationManaSpent": 0, "MinionCount": 3})
}

func TestRotationLimit(t *testing.T) {
	w, m := rotationModel(t)
	m.Groups[0] = triggerGroup("CastOnBlock")
	m.Config = map[string]build.ConfigValue{"triggerEnergyRate": {Value: "1000000"}}
	r := modelResult(t, w, m)
	checkWarning(t, r, "rotation")
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Усечённый расчёт выдан за полную ротацию")
	}
}

func TestGroupMinionSettings(t *testing.T) {
	w, m := rotationModel(t)
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "minionCount": {Value: "3"}}
	group := build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemSkeletalReaver", 10), rotationGem("SupportGemMeatShield", 1)}}
	m.Groups = []build.Group{group, group}
	m.Groups[0].MinionCount = 1
	m.Groups[1].MinionCount = 2
	m.Groups[1].MinionLevel = 30
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MinionCount": 1, "SpiritReserved": 99, "Group1MinionCount": 1, "Group2MinionCount": 2, "Group2MinionLevel": 30})
	if r.Stats["Group2DPS"] <= r.Stats["Group1DPS"]*2 {
		t.Fatal("Уровни двух групп не разделены")
	}
	m.Groups[1].MinionCount = 0
	checkValues(t, modelResult(t, w, m), map[string]float64{"SpiritReserved": 132, "Group2MinionCount": 3})
}

func TestManualRotationPriority(t *testing.T) {
	w, m := rotationModel(t)
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "1.4"}}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}})
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1RotationPosition": 1, "Group2RotationPosition": 2, "Group1Uses": 1, "Group2Uses": 0})
	m.Groups[1].RotationPriority = 3
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1RotationPosition": 2, "Group2RotationPosition": 1, "Group1Uses": 0, "Group2Uses": 1})
	m.Groups[0].RotationPriority = 3
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1RotationPosition": 1, "Group2RotationPosition": 2})
	m.Groups[0].RotationPriority = 5
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1RotationPosition": 2, "Group2RotationPosition": 1})
}

func TestPartyAuraSwitch(t *testing.T) {
	w, m := rotationModel(t)
	base := modelResult(t, w, m).Stats["FullDPS"]
	m.PartyAura = "50% increased Damage"
	if modelResult(t, w, m).Stats["FullDPS"] <= base {
		t.Fatal("Аура не действует")
	}
	m.Config = map[string]build.ConfigValue{"disablePartyAura": {Value: "true"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": base})
}
