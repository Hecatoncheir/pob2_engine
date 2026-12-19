package engine

import (
	"math"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestTornadoShotPhysicalDamageAndWeapon(t *testing.T) {
	w, m := arrowModel(t, "TornadoShot")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "5"}
	m.Config["enemyArmour"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	if math.Abs(r.Stats["BaseDotDPS"]-2631.0/60) > 1e-8 || r.Stats["BaseDuration"] != 15 || r.Stats["VortexLimit"] != 1 || r.Stats["VortexHitLimit"] != 6 || r.Stats["FullDotDPS"] <= 0 || r.Stats["FullHitDPS"] != 0 {
		t.Fatal("Неверный физический урон торнадо", r.Stats["BaseDotDPS"], r.Stats["BaseDuration"], r.Stats["VortexLimit"], r.Stats["VortexHitLimit"], r.Stats["FullDotDPS"], r.Stats["FullHitDPS"], r.Issues)
	}
	m.Config["enemyArmour"] = build.ConfigValue{Value: "100000"}
	armoured := modelResult(t, w, m)
	if math.Abs(armoured.Stats["FullDotDPS"]-r.Stats["FullDotDPS"]) > 1e-8 {
		t.Fatal("Броня не уменьшает периодический физический урон")
	}
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Projectile Damage"}
	projectile := modelResult(t, w, m)
	if math.Abs(projectile.Stats["FullDotDPS"]-2*r.Stats["FullDotDPS"]) > 1e-8 {
		t.Fatal("Модификаторы снарядов должны влиять на периодический урон торнадо")
	}
	m.Items[0].Raw = ""
	without := modelResult(t, w, m)
	if without.Stats["FullDotDPS"] > 0 {
		t.Fatal("Без лука торнадо не должно применяться")
	}
}

func TestTornadoShotHitLimitAndQuality(t *testing.T) {
	w, m := arrowModel(t, "TornadoShot")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "5"}
	m.Config["initialMana"] = build.ConfigValue{Value: "37"}
	m.Config["vortexProjectilesPerSecond"] = build.ConfigValue{Value: "2"}
	base := modelResult(t, w, m)
	if base.Stats["Group1Uses"] != 1 || math.Abs(base.Stats["DotActiveSeconds"]-3) > 1e-8 {
		t.Fatal("Один торнадо должен закончиться после шести попаданий", base.Stats["Group1Uses"], base.Stats["DotActiveSeconds"], base.Issues)
	}
	m.Groups[0].Gems[0].Quality = 20
	quality := modelResult(t, w, m)
	if math.Abs(quality.Stats["FullDotDPS"]-base.Stats["FullDotDPS"]) > 1e-8 {
		t.Fatal("Качество влияет на копии, а не на периодический урон")
	}
	for _, issue := range quality.Issues {
		if issue.Code == "unsupported" && strings.HasSuffix(issue.Path, ".quality") {
			return
		}
	}
	t.Fatal("Неучтённое качество скопированных снарядов должно сохранять предупреждение")
}

func TestVortexTrajectory(t *testing.T) {
	w, m := arrowModel(t, "TornadoShot", "PoisonBurstArrow")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3"}
	m.Config["aimVortex"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	if r.Stats["VortexRings"] < 1 || r.Stats["FullHitDPS"] <= 0 || r.Stats["VortexPeak"] != 1 {
		t.Fatal(r.Stats["VortexRings"], r.Stats["FullHitDPS"], r.Stats["VortexPeak"], r.Issues)
	}
	m.Config["projectileFlightSeconds"] = build.ConfigValue{Value: "4"}
	late := modelResult(t, w, m)
	if late.Stats["VortexRings"] != 0 || late.Stats["FullDotDPS"] != 0 || late.Stats["FullHitDPS"] <= r.Stats["FullHitDPS"] {
		t.Fatal(late.Stats["FullHitDPS"], r.Stats["FullHitDPS"])
	}
}
func TestVortexFiltersAndExhaustion(t *testing.T) {
	g := &damageGroup{id: tornadoShotID}
	g.damage.Stats = map[string]float64{"VortexHitLimit": 2, "VortexContactCooldown": .5}
	v := vortexField{owner: g, start: 1, end: 10}
	if v.accept(0, false, false) || v.accept(1, true, false) || v.accept(1, false, true) || !v.accept(1, false, false) {
		t.Fatal(v)
	}
	g.id = blazingVortexID
	if v.accept(1.49, false, false) || !v.accept(1.5, true, false) || v.accept(2, false, false) || v.end != 1.5 {
		t.Fatal(v)
	}
}
