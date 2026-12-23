package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"testing"
)

func TestGiftCluster(t *testing.T) {
	for _, tc := range []struct {
		n    string
		hits float64
	}{{"0", 0}, {"1", 1}, {"100", 15}} {
		w, m := trapModel(t, "ClusterTrap")
		m.Groups[0].Gems[0].Level = 10
		m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
		m.Config["trapSecondaryHits"] = build.ConfigValue{Value: tc.n}
		r := modelResult(t, w, m)
		requireNoGemLimit(t, r)
		checkValues(t, r, map[string]float64{"Group1Uses": 1, "SecondaryHits": tc.hits, "ImpalesApplied": 3 + tc.hits})
	}
}
func TestGiftExtraTrap(t *testing.T) {
	w, m := trapModel(t, "ContingencyPlan", "FireTrap")
	for _, group := range m.Groups {
		group.Gems[0].Level = 10
	}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	m.Config["trapDelay"] = build.ConfigValue{Value: "0.5"}
	r := modelResult(t, w, m)
	requireNoGemLimit(t, r)
	checkValues(t, r, map[string]float64{"Group1Uses": 1, "Group2Uses": 2, "TrapsTriggered": 2, "ContingencyExtra": 4, "TrapsOutsideTarget": 4, "RotationManaSpent": 87})
}
func TestGiftTrapCapacity(t *testing.T) {
	var f fight
	f.hazards.delay = 5
	f.gems.stats = map[string]float64{}
	f.gems.gifts.trapEnd = 1
	f.gems.gifts.trapLimit = 4
	g := &damageGroup{}
	g.damage.Stats = map[string]float64{"TrapThrow": 1}
	for i := range 12 {
		f.now = .05 * float64(i)
		f.place(g)
	}
	if len(f.hazards.pending) != 11 || f.hazards.pending[0].armed != 5.05 {
		t.Fatal(f.hazards.pending)
	}
	f.now = 2
	f.place(g)
	if len(f.hazards.pending) != 11 || f.gems.stats["TrapsReplaced"] != 2 {
		t.Fatal("При броске заменяется только самая старая ловушка")
	}
}

func giftBolt(t *testing.T, shot, buff string, frozen bool) calculation.Result {
	t.Helper()
	w, m, _ := boltBuild(t)
	m.Groups = nil
	for _, name := range []string{shot, buff} {
		id := "Metadata/Items/Gem/SkillGem" + name
		w.Gems = append(w.Gems, gem{ID: id})
		m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{{ID: id, Level: 10, Enabled: true}}})
	}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	if frozen {
		m.Config["enemyFrozen"] = build.ConfigValue{Value: "true"}
	}
	return modelResult(t, w, m)
}
func TestGiftCrossbow(t *testing.T) {
	r := giftBolt(t, "RapidShot", "EmergencyReload", false)
	requireNoGemLimit(t, r)
	checkValues(t, r, map[string]float64{"EmergencyLoads": 1})
	if r.Stats["EmergencyBolts"] <= 0 || r.Stats["EmergencyBolts"] > r.Stats["BoltCount"] {
		t.Fatal("Неверное число усиленных болтов")
	}
	for _, frozen := range []bool{false, true} {
		b := giftBolt(t, "FragmentationRounds", "ShardScavenger", frozen)
		requireNoGemLimit(t, b)
		if (b.Stats["FreeShardShots"] > 0) != frozen {
			t.Fatal("Собиратель осколков требует расход состояния")
		}
	}
}
func TestGiftPinnacle(t *testing.T) {
	for _, tc := range []struct {
		charges string
		spent   float64
	}{{"2", 0}, {"3", 3}} {
		w, m := rotationModel(t)
		power := "Metadata/Items/Gem/SkillGemPinnacleOfPower"
		w.Gems = append(w.Gems, gem{ID: power})
		m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}, {Enabled: true, Gems: []build.Gem{{ID: power, Level: 10, Enabled: true}}}}
		m.Level = 90
		m.Config = map[string]build.ConfigValue{"powerCharges": {Value: tc.charges}}
		r := modelResult(t, w, m)
		requireNoGemLimit(t, r)
		if r.Stats["PinnacleCharges"] != tc.spent || r.Stats["PowerChargesSpent"] != tc.spent {
			t.Fatal(tc, r.Stats["PinnacleCharges"])
		}
	}
}

func giftRite(name string) *damageGroup {
	id := "Metadata/Items/Gems/SkillGem" + name
	a := clientmeta.Actions(id)[0].Root
	g := &damageGroup{id: id, rite: &gemRite{id: a.ID, level: 10, part: a.Parts[0]}}
	g.damage.Stats = map[string]float64{}
	return g
}
func TestGiftShieldRecovery(t *testing.T) {
	g := giftRite("LiguriumSelfSacrificePlayer")
	g.damage.Stats["LifeSacrifice"] = 200
	var f fight
	f.gems.stats = map[string]float64{}
	f.sacrifice.max = 1000
	f.castGift(g)
	f.restoreSacrifice(0, 2)
	if f.sacrifice.current != 345 {
		t.Fatal(f.sacrifice)
	}
	f.restoreSacrifice(2, 7)
	if f.sacrifice.current != 690 {
		t.Fatal(f.sacrifice)
	}
}

func TestGiftRefutation(t *testing.T) {
	var f fight
	g := giftRite("Refutation")
	g.damage.Stats["RefutationMinimum"] = 7
	f.chainState.ward = 100
	f.chainState.capacity = 100
	s := map[string]float64{"StunThreshold": 1000, "EstimatedPhysicalHitTaken": 800}
	f.gems.stats = s
	f.raiseFortress(g)
	d := &sharedDefence{stats: s}
	if f.fortressBlock(d) {
		t.Fatal("Заблокирован неблокируемый удар")
	}
	f.gems.shieldBlockable = true
	if !f.fortressBlock(d) || f.fortressBlock(d) || s["GuardHeavyStuns"] != 1 || s["ParriedDuration"] != 2.9 || s["RefutationThreshold"] != 1000 {
		t.Fatal(s)
	}
}

func TestGiftTriskelion(t *testing.T) {
	var f fight
	f.gems.stats = map[string]float64{}
	g := giftRite("TriskelionCascade")
	f.gems.gifts.areas = 10
	f.prepareEmpower(g)
	cold := &damageGroup{id: "Metadata/Items/Gems/SkillGemIceNova"}
	f.applyGift(cold, 0.8)
	if cold.magic.penalty != -21 || cold.magic.areas != 6 || g.ready != 4 {
		t.Fatal(cold.magic, g.ready)
	}
	again := &damageGroup{id: cold.id}
	f.applyGift(again, 0.8)
	if again.magic.areas != 0 || again.magic.penalty != 0 {
		t.Fatal("Усиление использовано дважды")
	}
}
