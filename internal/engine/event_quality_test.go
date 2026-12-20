package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func qualityResult(id string, quality int) calculation.Result {
	r := calculation.Result{Stats: map[string]float64{}}
	applySkillStats(&r, build.Gem{ID: "Metadata/Items/" + id, Level: 20, Quality: quality, Enabled: true}, "test", false)
	return r
}

func TestEventQuality(t *testing.T) {
	for _, tc := range []struct {
		id, key string
		want    float64
	}{
		{"Gem/SkillGemLightningRod", "RodExtraBurstChance", 20},
		{"Gems/SkillGemFallingThunder", "ThunderMorePerCharge", 30},
		{"Gems/SkillGemComet", "EchoChance", 10},
		{"Gems/SkillGemIceNova", "MoreAgainstChilled", 20},
		{"Gems/SkillGemEarthshatter", "SpikeMorePerSpike", 6},
		{"Gems/SkillGemRollingSlam", "ActionStunThresholdPct", 100},
		{"Gems/SkillGemFrostBomb", "BombExtraCap", 10},
		{"Gems/SkillGemFlameWall", "QualityIgniteChanceMore", 20},
	} {
		r := qualityResult(tc.id, 20)
		if r.Stats[tc.key] != tc.want || qualityResult(tc.id, 0).Stats[tc.key] != 0 || len(messages(r.Issues)) != 0 {
			t.Errorf("%s %v %v", tc.id, r.Stats, r.Issues)
		}
	}
}

func TestFrostBombPulsesAndExpiry(t *testing.T) {
	for _, tc := range []struct{ pulses, want float64 }{{1, 30}, {3, 34}, {18, 60}} {
		r := qualityResult("Gems/SkillGemFrostBomb", 20)
		g := damageGroup{id: "Metadata/Items/Gems/SkillGemFrostBomb", damage: native.SkillDamage{Stats: r.Stats}}
		g.prepareBomb(&r, tc.pulses)
		if got := g.damage.Stats["BombExposurePct"]; got != tc.want {
			t.Fatal(tc, got)
		}
		var win bombWindow
		win.start(&g, 1)
		if win.pct != tc.want || win.until <= 1 || win.first != 30 || win.step != 2 {
			t.Fatal(win)
		}
	}
}

func TestLightningRodBurstAndWeapon(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gem/SkillGemLightningRod"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems[0] = build.Gem{ID: id, Level: 20, Enabled: true, Quality: 20}
	if modelResult(t, w, m).Stats["HitDPS"] != 0 {
		t.Fatal("Разряд без лука")
	}
	w.Items[0].Item.ID = "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow1"
	m.Config["rodChains"] = build.ConfigValue{Type: "number", Value: "2"}
	r := modelResult(t, w, m)
	s := r.Stats
	if s["AttackDamagePct"] != 94 || s["ConversionPct"] != 100 || s["LightningAverage"] <= 0 || s["PhysicalAverage"] != 0 {
		t.Fatal(s["AttackDamagePct"], s["LightningAverage"], r.Issues)
	}
	if n := s["Group1Uses"]; n == 0 || s["Group1Strikes"] != n*3+math.Floor(n*.2) {
		t.Fatal(n, s["Group1Strikes"], r.Issues)
	}
}

func TestChargedProjectileOnly(t *testing.T) {
	r := qualityResult("Gems/SkillGemFallingThunder", 20)
	g := damageGroup{charge: clientmeta.ChargeAction("Metadata/Items/Gems/SkillGemFallingThunder"), damage: native.SkillDamage{Stats: r.Stats}}
	if g.charge.Kind != "thunder" || g.chargeMultiplier(0) != 0 || g.chargeMultiplier(2) != 5.2 {
		t.Fatal(g.charge, g.chargeMultiplier(2))
	}
}

func TestAttributeCostAndActionThreshold(t *testing.T) {
	r := qualityResult("Gems/SkillGemRollingSlam", 20)
	r.Stats["Life"] = 1000
	r.Stats["ManaCost"] = 100
	r.Stats["BaseManaCost"] = 100
	r.Modifiers = append(r.Modifiers, modifier.Additional("6% of Skill Mana Costs Converted to Life Costs", "tree")...)
	r.Modifiers.Add("StunThreshold", modifier.Increase, 20, "passive")
	shieldThresholds(&r)
	applyManaBonuses(&r)
	if r.Stats["StunThreshold"] != 1200 || r.Stats["StunThresholdDuringAction"] != 2200 || r.Stats["ManaCost"] != 94 || r.Stats["LifeCost"] != 6 {
		t.Fatal(r.Stats)
	}
}

func TestAdditionalLifeCostAndParry(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"BaseManaCost": 40, "ManaCost": 40}}
	r.Modifiers.Add("ManaCost", modifier.More, 25, "support")
	r.Modifiers.Add("LifeInstead", modifier.Base, 20, "passive")
	r.Modifiers.Add("AdditionalLifeCost", modifier.Base, 1, "passive")
	finalSkillCosts(&r)
	if r.Stats["ManaCost"] != 40 || r.Stats["LifeCost"] != 60 {
		t.Fatal(r.Stats)
	}
	m := build.Model{Config: map[string]build.ConfigValue{"enemyBaseCrit": {Value: "15"}}}
	reportIncoming(m, &r)
	if r.Stats["EnemyCritChance"] != 15 {
		t.Fatal(r.Stats)
	}
	r.Modifiers.Add("CannotTakeCritical", modifier.Base, 1, "passive")
	reportIncoming(m, &r)
	if r.Stats["EnemyCritChance"] != 0 {
		t.Fatal(r.Stats)
	}
}

func TestSpiritQualityRequiresKnownSpell(t *testing.T) {
	chain := clientmeta.Actions("Metadata/Items/Gems/SkillGemSpiritsOfSolerai")[0]
	if !spiritQualityKnown(chain) {
		t.Fatal("Пропущено качество заклинания духа при пустом свойстве основного действия")
	}
	spell := chain.Linked[0]
	chain.Root.Quality = map[string]float64{"new": 1}
	if spiritQualityKnown(chain) {
		t.Fatal("Неизвестный бонус основного действия требует предупреждения")
	}
	chain.Root.Quality = nil
	spell.Quality = map[string]float64{"active_skill_fire_damage_+%_final": 1000, "new": 1}
	chain.Linked = []clientmeta.Action{spell}
	if spiritQualityKnown(chain) {
		t.Fatal("Неизвестный бонус заклинания духа требует предупреждения")
	}
}
