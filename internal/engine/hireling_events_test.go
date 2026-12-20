package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestHirelingGuardOnlyInterceptsSharedDamage(t *testing.T) {
	h := &hireling{guard: 30, guardEnd: 2}
	p := defenceSeries{loyalty: 50, companion: 100, pet: &fightingPet{uptime: 10, hireling: h}}
	s := map[string]float64{}
	if got := p.shareWithCompanion(40, s); got != 20 || p.companion != 100 || h.guard != 10 {
		t.Fatal(got, p.companion, h.guard)
	}
	p.at = 2
	if got := p.shareWithCompanion(60, s); got != 30 || p.companion != 70 || s["CompanionGuardAbsorbed"] != 20 {
		t.Fatal(got, p.companion, s)
	}
}

func TestHirelingSupportUsesSocketedAttack(t *testing.T) {
	id := "Metadata/Items/Gem/SupportGemSoulbreaker"
	if !clientmeta.IgnoresMinionTypes(id) {
		t.Fatal(id)
	}
	for _, root := range []string{mercenaryGem, squireGem} {
		gems := []build.Gem{{ID: root, Enabled: true}, {ID: "Metadata/Items/Gem/SkillGemPlayerDefault1HMace", Enabled: true}}
		rule := clientmeta.Support{Required: []string{"Attack"}}
		if got := companionMismatch(gems, id, rule); got != noMinionTypes {
			t.Fatal(root, got)
		}
		if got := companionMismatch(gems, "", rule); got != "" {
			t.Fatal(root, got)
		}
		if got := companionMismatch(gems, "", clientmeta.Support{Required: []string{"Bow"}}); got == "" {
			t.Fatal(root, "Для булавы прошла поддержка лука")
		}
	}
}

func TestStanceQualityLimitsAdditionalHits(t *testing.T) {
	for _, extra := range []int{0, 2} {
		a := attackSeries{id: "VaultingImpactPlayer"}
		a.other.Stats = map[string]float64{"broken_stance_hit_limit": 10, "exploit_debuff_attack_damage_to_convert_to_magnitude_%": 20}
		var f fight
		f.control.dazedUntil = 4
		var g damageGroup
		g.damage.Stats = map[string]float64{"AverageDamage": 100, "HitChance": 100, "PhysicalAverage": 100, "QualityStanceHits": float64(extra)}
		a.after(&f, &g, 1)
		for range 14 {
			f.applyStance(&g)
		}
		if g.stanceBonus != float64(10+extra)*20 || f.stance.remaining != 0 {
			t.Fatal(g.stanceBonus, f.stance.remaining)
		}
	}
}
