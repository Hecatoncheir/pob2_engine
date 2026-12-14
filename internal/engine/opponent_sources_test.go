package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestTargetReferenceAndOverride(t *testing.T) {
	w, m := stormModel(t)
	for k, v := range map[string]string{
		"enemyProfile":       "Metadata/Monsters/Breach/BreachOverseerBoss/ItThatReturned",
		"enemyResistanceSet": "MinorLightningResist", "enemyResistanceVariant": "4", "enemyLevel": "82",
		"enemyLife": "100", "enemyLifeMore": "90", "enemyFinalLife": "170", "enemyEnergyShield": "50",
		"enemyColdResist": "0", "enemyAilmentThreshold": "124",
	} {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyLife": 170, "EnemyHitPool": 220, "EnemyLightningResist": 45})
	src := opponentSources(m, r.Stats)
	for k, want := range map[string]string{"enemyLife": "manualFinal", "enemyLightningResist": "template", "enemyColdResist": "manual", "enemyChaosResist": "default", "enemyAilmentThreshold": "manual", "profile": "client"} {
		if src[k] != want {
			t.Errorf("%s = %v", k, src[k])
		}
	}
	m.Config["enemyLevel"] = build.ConfigValue{Value: "82.5"}
	if profileLevel(m) != 0 || profileTemplate(m) != nil {
		t.Fatal("Уровень округлён")
	}
}

func TestAllProfileLevels(t *testing.T) {
	for id, monster := range clientmeta.Opponents().Monsters {
		if ranks[opponentKind(id)] == "" || monster.RU == "" {
			t.Fatal(id)
		}
	}
	for name, variants := range clientmeta.Opponents().Resistances {
		for _, bands := range variants {
			for level := 1; level <= 100; level++ {
				if len(resistanceValues(bands, level)) != len(bands) {
					t.Fatal(name, level)
				}
			}
		}
	}
}
