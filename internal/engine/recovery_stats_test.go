package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestRecoupAfterMixedHits(t *testing.T) {
	s := map[string]float64{"LifeUnreserved": 300, "EstimatedHitTaken": 100, "DefenceRollFactor": 1, "EstimatedPhysicalHitTaken": 60, "EstimatedColdHitTaken": 40}
	r := calculation.Result{Stats: s}
	r.Modifiers.Add("LifeRecoup", modifier.Base, 20, "test")
	r.Modifiers.Add("PhysicalLifeRecoup", modifier.Base, 10, "test")
	r.Modifiers.Add("ElementalLifeRecoup", modifier.Base, 10, "test")
	recoupStats(&r)
	p := defenceSeries{life: 300}
	p.take(s)
	p.recover(4, s)
	if s["RecoupSeconds"] != 8 || p.life != 215 {
		t.Fatal(p, s)
	}
	p.take(s)
	p.recover(9, s)
	if p.life != 148.75 {
		t.Fatal(p, s)
	}
	p.recover(15, s)
	if p.life != 160 || s["LifeRecouped"] != 60 {
		t.Fatal(p, s)
	}
	r.Modifiers.Add("RecoupSpeed", modifier.Increase, 60, "test")
	recoupStats(&r)
	if s["RecoupSeconds"] != 5 {
		t.Fatal(s)
	}
}

func TestExpectedFlaskUsesAndRecovery(t *testing.T) {
	s := map[string]float64{}
	r := calculation.Result{Stats: s}
	for k, v := range map[string]float64{"LifeFlaskCapacity": 40, "LifeFlaskCost": 10, "LifeFlaskSeconds": 3, "LifeFlaskAmount": 60, "SaveFlaskCharge": 20} {
		r.Modifiers.Add(k, modifier.Base, v, "test")
	}
	r.Modifiers.Add("LifeFlaskRate", modifier.Increase, 50, "test")
	r.Modifiers.Add("LifeFlaskCost", modifier.Increase, -20, "test")
	passiveStats(&r)
	reportFlasks(&r)
	if s["LifeFlaskDuration"] != 2 || s["LifeFlaskPerSecond"] != 30 || s["LifeFlaskCost"] != 8 || s["LifeFlaskUses"] != 5 || s["LifeFlaskExpectedUses"] != 6.25 {
		t.Fatal(s)
	}
}

func TestLichManaAndMight(t *testing.T) {
	s := map[string]float64{"Life": 500, "Mana": 250, "ManaUnreserved": 250}
	r := calculation.Result{Stats: s}
	for key, v := range map[string]float64{"NoInherentManaRegen": 1, "ManaRegenFromLife": 2, "Conduit": 1, "UnholyMightPerMana": 4} {
		r.Modifiers.Add(key, modifier.Base, v, "test")
	}
	native.Rates(1, s, &r.Modifiers)
	conduit(build.Model{}, &r)
	if s["ManaRegenPerSecond"] != 10 || math.Abs(r.Modifiers.Resolve("GainChaos", nil).Base-32.4) > 1e-8 {
		t.Fatal(s)
	}
}

func TestGemPreview(t *testing.T) {
	g := gem{ID: "Metadata/Items/Gem/SkillGemBonestorm"}
	if len(gemPreview(g, 10, 0)) != 0 {
		t.Fatal("нулевое качество")
	}
	lines := gemPreview(g, 10, 20)
	if len(lines) != 2 || lines[1]["text"] != "Множитель скорости сотворения чар, % +10" {
		t.Fatal(lines)
	}
}
