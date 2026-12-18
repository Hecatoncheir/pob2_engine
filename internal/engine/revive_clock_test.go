package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestRevivalMarch(t *testing.T) {
	f := fight{seconds: 20}
	f.chainState.ward, f.chainState.capacity, f.chainState.regen = 75, 100, 5
	s := map[string]float64{"MarchLifePct": 700, "MarchMaxWard": 244, "MarchCooldown": 4}
	f.gems.stats = s
	p := &minionPack{count: 2, life: 350, group: &damageGroup{}}
	p.setRecent(build.Model{})
	v := &f.gems.revival
	v.delay, v.sacrifice, v.packs = 8, true, []*minionPack{p}
	f.gems.corpses = 1
	f.spendCorpses(1)
	if p.dead != 0 || f.gems.availableCorpses() != 2 {
		t.Fatal("Жертва выбрана вместо обычного трупа")
	}
	f.spendCorpses(2)
	if p.dead != 1 || v.due != 8 || v.retry != 4 || s["MarchWardSpent"] != 50 {
		t.Fatal(*v, s)
	}
	f.now = 4
	f.reviveStep()
	if f.corpseReady() != 5 || p.dead != 1 {
		t.Fatal(*v)
	}
	f.now = 5
	f.reviveStep()
	if v.fallen != 0 || v.due != 0 || s["MarchWardSpent"] != 100 || *f.chainState.pool(&f) != 0 {
		t.Fatal(*v, s)
	}
	p.life = 2000
	f.spendCorpses(1)
	f.now = 9
	f.reviveStep()
	if v.retry != 0 || f.corpseReady() != 13 {
		t.Fatal(*v)
	}
	f.now = 13
	f.reviveStep()
	if p.dead != 0 || s["MarchRevived"] != 2 || s["SkeletonsRevived"] != 1 {
		t.Fatal(*v, s)
	}
	p.report(s, "", 20)
	if s["MinionActiveSeconds"] != 13.5 {
		t.Fatal(s)
	}
}
func TestRevivalClock(t *testing.T) {
	p := &minionPack{count: 3}
	p.setRecent(build.Model{})
	v := reviveClock{delay: 8, packs: []*minionPack{p}}
	for _, tc := range []struct{ at, expected float64 }{{0, 8}, {1, 9}, {7, 9 + 8./3}} {
		if v.kill(1, tc.at) != 1 || math.Abs(v.due-tc.expected) > timeEpsilon {
			t.Fatal(v, tc)
		}
	}
	if v.kill(1, 8) != 0 {
		t.Fatal("Второе списание одного скелета")
	}
}

func TestRevivalCold(t *testing.T) {
	const support = "Metadata/Items/Gem/SupportGemCrazedMinionsTwo"
	check := func(age string) map[string]float64 {
		return fateModel(t, "", support, map[string]string{"minionsRevivedRecently": "true", "revivedSecondsAgo": age, "freezeThreshold": "40"}).Stats
	}
	fresh, old := check("0"), check("4")
	if fresh["Group1RecentlyRevivedSeconds"] != 8 || fresh["RevivedColdHits"] <= 0 || fresh["RevivedFreezes"] <= 0 || old["RevivedColdHits"] != 0 || old["FullDPS"] >= fresh["FullDPS"] {
		t.Fatalf("После возрождения %g попаданий, %g заморозок, урон %g против %g", fresh["RevivedColdHits"], fresh["RevivedFreezes"], fresh["FullDPS"], old["FullDPS"])
	}
}
func TestRevivalReserve(t *testing.T) {
	checkValues(t, fateModel(t, "", "Metadata/Items/Gem/SupportGemEnormity", nil), map[string]float64{"SpiritReserved": 86})
}

func TestCompanionShare(t *testing.T) {
	p := fightingPet{uptime: 10}
	v := defenceSeries{pet: &p, companion: 70, loyalty: 10, romira: 200}
	s := map[string]float64{"RecoupSeconds": 8}
	for i := 1; i <= 7; i++ {
		v.at = float64(i)
		if v.shareWithCompanion(100, s) != 90 {
			t.Fatal(v)
		}
	}
	if v.shareWithCompanion(100, s) != 100 || s["RomiraRecoupCreated"] != 140 || p.uptime != 7 || len(v.recoup) != 7 {
		t.Fatal(s, v)
	}
}
func TestManifestWeapon(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gem/SkillGemAscendancyManifestWeapon"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems[0] = build.Gem{ID: id, Level: 10, Enabled: true}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}, "campaignSpirit": {Value: "100"}}
	r := modelResult(t, w, m)
	s := r.Stats
	if s["Group1CompanionStrikes"] < 1 || s["Group1CompanionSpecials"] != 2 || s["Group1CompanionHit"] <= 8 || s["FullDPS"] <= 0 {
		t.Fatalf("Обычные %g, особые %g, удар %g, урон %g", s["Group1CompanionStrikes"], s["Group1CompanionSpecials"], s["Group1CompanionHit"], s["FullDPS"])
	}
	m.Items = nil
	m.Slots = nil
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 0})
}
