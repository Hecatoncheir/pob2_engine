package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"testing"
)

func TestOpponentProfile(t *testing.T) {
	w, m := stormModel(t)
	for k, v := range map[string]string{
		"enemyProfile": "Metadata/Monsters/Breach/BreachOverseerBoss/ItThatReturned",
		"enemyLife":    "100", "enemyEnergyShield": "50", "enemyLifeMore": "50", "enemyLevel": "82",
		"enemyResistanceSet": "MinorLightningResist", "enemyResistanceVariant": "4",
	} {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyBaseArmour": 5375, "EnemyLife": 150, "EnemyHitPool": 200, "EnemyLightningResist": 45})
	if opponentReport(m, r.Stats)["kind"] != "pinnacle" || m.Config["enemyLightningResist"].Value != "" {
		t.Fatal("Профиль цели или исходные условия изменились")
	}
	m.Config["enemyLightningResist"] = build.ConfigValue{Value: "0"}
	m.Config["enemyLife"] = build.ConfigValue{Value: "1"}
	delete(m.Config, "enemyEnergyShield")
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyLightningResist": 0, "TargetKillPct": 100})
	if r.Stats["TargetKillSeconds"] <= 0 || r.Stats["TargetKillSeconds"] > 10 {
		t.Fatal(r.Stats["TargetKillSeconds"])
	}
	m.Config["enemyLife"] = build.ConfigValue{Value: "1e308"}
	r = modelResult(t, w, m)
	if _, ok := r.Stats["EnemyHitPool"]; ok {
		t.Fatal("Недопустимое здоровье цели")
	}
}

func TestIncomingHitTerminatesRotation(t *testing.T) {
	w, m := stormModel(t)
	before := modelResult(t, w, m)
	if _, ok := before.Stats["TargetKillPct"]; ok {
		t.Fatal("Вероятность убийства без здоровья цели")
	}
	m.Config["initialShield"] = build.ConfigValue{Value: "0"}
	m.Config["incomingInterval"] = build.ConfigValue{Value: "1"}
	m.Config["physicalHit"] = build.ConfigValue{Value: "100000"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"IncomingHits": 1, "CharacterDeathPct": 100, "RotationLifeRemaining": 0})
	if r.Stats["FullDPS"] >= before.Stats["FullDPS"] {
		t.Fatal("После смерти продолжились попадания")
	}
}

func TestShieldRechargeBetweenHits(t *testing.T) {
	p := &stormPlan{stats: map[string]float64{"EnergyShield": 100, "EnergyShieldRechargePerSecond": 50}}
	p.snapshots = map[shieldState]map[string]float64{
		{recent: true, active: true}: {"MovementSpeedPct": 3},
		{active: true, full: true}:   {"MovementSpeedPct": 3, "Evasion": 1200},
	}
	b := stormRun{stormPlan: p, out: map[string]float64{}, rechargeAt: 2, f: fight{seconds: 10}}
	b.tickDefence(10)
	checkValues(t, calculation.Result{Stats: b.out}, map[string]float64{
		"ShieldUptimePct": 80, "FullShieldUptimePct": 60, "HitRecentlyUptimePct": 40,
		"RotationAverageMovementSpeedPct": 2.4, "RotationAverageEvasion": 720,
	})
}

func TestCoveragePending(t *testing.T) {
	r := calculation.Result{}
	assumption(&r, "FullDPS", "Оценка")
	diagnostic(&r, "info", "target", "Параметры")
	if coverage(r.Issues)["status"] != "estimated" || len(messages(r.Issues)) != 0 {
		t.Fatal(r.Issues)
	}
	missing(&r, "enemyLife", "Здоровье")
	warn(&r, "skill", "Нет механики")
	if coverage(r.Issues)["status"] != "partial" || len(messages(r.Issues)) != 2 {
		t.Fatal(r.Issues)
	}
}
