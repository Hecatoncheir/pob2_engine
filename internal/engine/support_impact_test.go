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

func TestChaosGainsUseOriginalRanges(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	for _, part := range []struct {
		name   string
		damage float64
	}{{"fire", 100}, {"cold", 50}, {"lightning", 25}, {"physical", 10}} {
		addRange(&r, part.name, weaponStats{Min: part.damage, Max: 2 * part.damage}, 1, "test")
	}
	// Прибавка огня не должна стать источником дополнительного хаоса.
	r.Modifiers.Add("GainFire", modifier.Base, 50, "test")
	for _, name := range []string{"Fire", "Cold", "Lightning", "Physical"} {
		r.Modifiers.Add(name+"AsExtraChaos", modifier.Base, 40, "test")
	}
	applyGains(&r)
	scope := modifier.Scope{"chaos": true}
	if lo, hi := r.Modifiers.Resolve("DamageMin", scope).Base, r.Modifiers.Resolve("DamageMax", scope).Base; lo != 74 || hi != 148 {
		t.Fatal(lo, hi)
	}
}

func TestTimedGainDoesNotStackOrSurviveExpiry(t *testing.T) {
	w := buffWindow{}
	w.start(1, 10, 6000, 30)
	w.start(3, 10, 6000, 30)
	if w.at(8) != 30 || w.at(9) != 0 || w.uptime != 8 {
		t.Fatal(w)
	}
	w.start(9, 10, 6000, 20)
	if w.at(9) != 20 || w.at(10) != 0 || w.uptime != 9 {
		t.Fatal(w)
	}
}

func TestFrostWindowAffectsFollowingChaosHits(t *testing.T) {
	d := native.SkillDamage{Stats: map[string]float64{"ChaosAverage": 120}}
	f := fight{seconds: 5}
	f.gains.chaosFreeze.start(0, 5, 2000, 1)
	g := damageGroup{damage: d}
	if f.grantHit(&g, d).ColdBuildup() != 120 || d.ColdBuildup() != 0 {
		t.Fatal("Не отделена исходная группа")
	}
	f.now = 2
	if f.grantHit(&g, d).ColdBuildup() != 0 {
		t.Fatal("Эффект продолжился после истечения")
	}
}

func TestChargedProjectileConditions(t *testing.T) {
	for _, tc := range []struct {
		angle, seconds string
		want           float64
	}{{"0", "0.99", 0}, {"40", "1", 1}, {"40.1", "1", 0}, {"359", "1", 1}} {
		m := build.Model{Config: map[string]build.ConfigValue{"shotAngle": {Value: tc.angle}, "aimSeconds": {Value: tc.seconds}}}
		r := calculation.Result{Stats: map[string]float64{}}
		a := supportAction{m, &r, "test"}
		if !a.apply("Metadata/Items/Gem/SupportGemAlignment", 1) {
			t.Fatal("Не найдено действие")
		}
		impactConditions(m, &r)
		if r.Stats["MatchedDirection"] != tc.want {
			t.Fatal(tc, r.Stats)
		}
	}
	// При шаге 50% первое применение срабатывает с вероятностью 1/2,
	// второе гарантировано. Средняя длина серии равна 1,5 применения.
	if math.Abs(novaFrequency(.5)-2./3) > 1e-10 || novaFrequency(0) != 0 {
		t.Fatal("Неверная частота залпов")
	}
}

func TestHeraldUsesSecondaryAction(t *testing.T) {
	for _, id := range []string{"Metadata/Items/Gems/SkillGemHeraldOfThunder", "Metadata/Items/Gems/UniqueSkillGemHeraldOfThunder"} {
		a, ok := heraldHit(id)
		if !ok {
			t.Fatal(id)
		}
		r := calculation.Result{Stats: map[string]float64{}}
		m := build.Model{Config: map[string]build.ConfigValue{"heraldShockedKills": {Value: "2"}, "heraldFollowUps": {Value: "12"}}}
		if n := heraldCount(m, &r, build.Gem{Level: 10}, a); n != 4 {
			t.Fatal(n)
		}
		m.Config["heraldFollowUps"] = build.ConfigValue{Value: "3"}
		if n := heraldCount(m, &r, build.Gem{Level: 10}, a); n != 3 {
			t.Fatal(n)
		}
		delete(m.Config, "heraldShockedKills")
		if n := heraldCount(m, &r, build.Gem{Level: 10}, a); n != 0 {
			t.Fatal(n)
		}
	}
}

func TestEquipmentMetadataAndRuneValues(t *testing.T) {
	c := Calculator{}
	x := c.parseItem("Rarity: RARE\nTest\nShabby Hood\nUnique ID: 123abc\nImplicits: 1\nLevelReq: 8\nEvasion: 34\n49% increased Evasion and Energy Shield\nEnergy Shield: 22\n4.7 Life Regeneration per second\n+1 to Level of all Trap Skills")
	if x.level != 8 || x.mods.Resolve("TrapLevel", nil).Base != 1 || x.mods.Resolve("Evasion", nil).Base != 34 || x.mods.Resolve("LifeRegenRate", nil).Base != 4.7 {
		t.Fatal(x)
	}
	if clientmeta.ClientBuild() != "27491293" {
		t.Fatal("Сверьте примеры со снимком клиента")
	}
}
