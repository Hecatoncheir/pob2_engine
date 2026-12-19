package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestBlazingVortexFireAndWeapon(t *testing.T) {
	w, m := arrowModel(t, "BlazingVortex")
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "5"}
	short := modelResult(t, w, m)
	if math.Abs(short.Stats["BaseDotDPS"]-2631.0/60) > 1e-8 || short.Stats["BaseDuration"] != 15 || short.Stats["FullDotDPS"] <= 0 {
		t.Fatalf("Не рассчитан огонь вихря: %+v, замечания: %+v", short.Stats, short.Issues)
	}
	if short.Stats["FullHitDPS"] != 0 {
		t.Fatal("Пуск снаряда вверх не является попаданием по цели")
	}
	if math.Abs(short.Stats["DotActiveSeconds"]-13.0/3) > 1e-8 || math.Abs(short.Stats["FullDotDPS"]-2631.0/60*13/15) > 1e-8 {
		t.Fatal("Урон должен учитывать только время после завершения выстрела", short.Stats["DotActiveSeconds"], short.Stats["FullDotDPS"])
	}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	long := modelResult(t, w, m)
	if long.Stats["DotActiveSeconds"] <= short.Stats["DotActiveSeconds"] || long.Stats["FullDotDPS"] <= short.Stats["FullDotDPS"] {
		t.Fatal("Длительность присутствия цели в вихре не учитывается")
	}
	m.Items[0].Raw = ""
	without := modelResult(t, w, m)
	if without.Stats["FullDotDPS"] > 0 {
		t.Fatal("Вихрь применён без требуемого лука")
	}
}

func TestBlazingVortexResistanceAndIncompleteCast(t *testing.T) {
	w, m := arrowModel(t, "BlazingVortex")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "5"}
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "0"}
	base := modelResult(t, w, m)
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "50"}
	resisted := modelResult(t, w, m)
	if math.Abs(resisted.Stats["FullDotDPS"]-base.Stats["FullDotDPS"]/2) > 1e-8 {
		t.Fatal("Сопротивление огню не учитывается")
	}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	m.Config["customMods"] = build.ConfigValue{Value: "80% reduced Attack Speed"}
	if r := modelResult(t, w, m); r.Stats["FullDotDPS"] != 0 || r.Stats["Group1Uses"] != 0 {
		t.Fatal("Незавершённый выстрел не должен создавать вихрь")
	}
}

func TestBlazingVortexProjectileDamage(t *testing.T) {
	w, m := arrowModel(t, "BlazingVortex")
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "0"}
	base := modelResult(t, w, m)
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Projectile Damage"}
	projectile := modelResult(t, w, m)
	if math.Abs(projectile.Stats["FullDotDPS"]-2*base.Stats["FullDotDPS"]) > 1e-8 {
		t.Fatal("Постепенный урон вихря должен учитывать урон снарядов", projectile.Stats["FullDotDPS"], base.Stats["FullDotDPS"])
	}
}

func TestBlazingVortexFullDuration(t *testing.T) {
	w, m := arrowModel(t, "BlazingVortex")
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "16"}
	m.Config["customMods"] = build.ConfigValue{Value: "50% reduced Cooldown Recovery Rate"}
	r := modelResult(t, w, m)
	if math.Abs(r.Stats["DotActiveSeconds"]-15) > 1e-8 || math.Abs(r.Stats["FullDotDPS"]-2631.0/60*15/16) > 1e-8 {
		t.Fatal("Вихрь должен закончиться по истечении длительности", r.Stats["DotActiveSeconds"], r.Stats["FullDotDPS"])
	}
}

func TestBlazingVortexCopyLimit(t *testing.T) {
	w, m := arrowModel(t, "BlazingVortex")
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "5"}
	m.Config["vortexProjectilesPerSecond"] = build.ConfigValue{Value: "2"}
	base := modelResult(t, w, m)
	if math.Abs(base.Stats["DotActiveSeconds"]-1.5) > 1e-8 || base.Stats["VortexLimit"] != 8 || base.Stats["VortexHitLimit"] != 3 {
		t.Fatal("Один вихрь исчезает после трёх попаданий, предел вихрей равен восьми", base.Stats["DotActiveSeconds"], base.Stats["VortexLimit"], base.Stats["VortexHitLimit"])
	}
	m.Groups[0].Gems[0].Quality = 19
	if r := modelResult(t, w, m); r.Stats["VortexLimit"] != 9 {
		t.Fatal("Предел числа вихрей должен быть целым", r.Stats["VortexLimit"])
	}
	m.Groups[0].Gems[0].Quality = 20
	quality := modelResult(t, w, m)
	if math.Abs(quality.Stats["DotActiveSeconds"]-1.5) > 1e-8 || quality.Stats["VortexLimit"] != 10 || quality.Stats["VortexHitLimit"] != 3 {
		t.Fatal("Качество увеличивает число вихрей, но не число попаданий на один вихрь", quality.Stats["DotActiveSeconds"], quality.Stats["VortexLimit"], quality.Stats["VortexHitLimit"])
	}
	checkValues(t, quality, map[string]float64{"VortexPeak": 8, "VortexCreated": 8, "VortexExternalAbsorbed": 3, "VortexRings": 3})
	checkVortexSource(t, quality.Issues)
}

func checkVortexSource(t *testing.T, issues []build.Issue) {
	t.Helper()
	missing := false
	for _, issue := range issues {
		if issue.Code == "unsupported" {
			t.Errorf("Неподдержанное свойство: %v", issue)
		}
		if issue.Code == "missing" && issue.Path == "config.vortexProjectileGroup" {
			missing = true
		}
	}
	if !missing {
		t.Fatal("У внешнего потока нет источника урона", issues)
	}
}

func TestVortexExternalAndChain(t *testing.T) {
	w, m := arrowModel(t, "BlazingVortex", "PoisonBurstArrow")
	m.Config["enemyArmour"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	m.Config["vortexProjectilesPerSecond"] = build.ConfigValue{Value: "2"}
	noSource := modelResult(t, w, m)
	m.Config["vortexProjectileGroup"] = build.ConfigValue{Value: "2"}
	single := modelResult(t, w, m)
	m.Config["vortexPathCount"] = build.ConfigValue{Value: "3"}
	chain := modelResult(t, w, m)
	checkValues(t, chain, map[string]float64{
		"VortexRings": 9, "VortexProjectiles": 45, "VortexShotsAtTarget": 3, "VortexRecopies": 6, "VortexPeak": 8,
		"Group2Uses": single.Stats["Group2Uses"], "RotationManaSpent": noSource.Stats["RotationManaSpent"],
	})
	// При 20% штрафа два лишних копирования оставляют 64% урона внешней атаки.
	base := noSource.Stats["FullHitDPS"]
	if single.Stats["FullHitDPS"] <= base || math.Abs(chain.Stats["FullHitDPS"]-base-.64*(single.Stats["FullHitDPS"]-base)) > 1e-8 {
		t.Fatal(base, single.Stats["FullHitDPS"], chain.Stats["FullHitDPS"])
	}
	m.Config["vortexCopyDistance"] = build.ConfigValue{Value: "6"}
	edge := modelResult(t, w, m)
	checkValues(t, edge, map[string]float64{"FullHitDPS": chain.Stats["FullHitDPS"], "FullDotDPS": 0})
	m.Config["vortexCopyDistance"] = build.ConfigValue{Value: "6.01"}
	far := modelResult(t, w, m)
	checkValues(t, far, map[string]float64{"VortexOutOfRange": 3, "FullHitDPS": base})
}
