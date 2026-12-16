package engine

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestEffigyDeathsWithoutProjectiles(t *testing.T) {
	var ref struct {
		Client, Tree, Formula string
		Level                 int
		Conditions            map[string]string
		Expected              map[string]float64
		Bins                  []float64
	}
	raw, err := os.ReadFile("../../testdata/native/effigy.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	v := LeagueVersion()
	if v.Client != ref.Client || v.Tree != ref.Tree || formulaVersion != ref.Formula {
		t.Fatal(v)
	}
	w, m := supportModel(t)
	const hardy = "Metadata/Items/Gem/SupportGemHardyTotemsThree"
	w.Gems = append(w.Gems, gem{ID: darkEffigy}, gem{ID: hardy, Support: true})
	m.Groups[0].Gems = []build.Gem{{ID: darkEffigy, Level: ref.Level, Enabled: true}, {ID: hardy, Level: 1, Enabled: true}}
	m.Config = map[string]build.ConfigValue{}
	for k, v := range ref.Conditions {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	r := modelResult(t, w, m)
	checkValues(t, r, ref.Expected)
	if r.CombatLog == nil || len(r.CombatLog.Bins) != len(ref.Bins) {
		t.Fatal("Нет журнала гибели тотема")
	}
	assertDamageBins(t, r.CombatLog)
	for i, v := range ref.Bins {
		if math.Abs(r.CombatLog.Bins[i]-v) > 1e-8 {
			t.Fatal(r.CombatLog.Bins)
		}
	}
}

func TestMysticismLinger(t *testing.T) {
	f := fight{mystic: mysticism{more: 20, linger: .25}, sacrifice: spellSacrifice{current: 80, max: 80}}
	g := damageGroup{id: arcID, damage: native.SkillDamage{Stats: map[string]float64{"ManaCost": 30}}}
	f.payMana(&g, f.manaPrice(&g))
	f.now = .24
	f.payMana(&g, f.manaPrice(&g))
	if f.canSpendShield(&g) || f.mystic.spent != 60 || f.mystic.shortage != 1 {
		t.Fatal(f.mystic)
	}
	f.now = .25
	if f.manaPrice(&g) != 30 || !f.canSpendShield(&g) {
		t.Fatal("Повторная оплата продлила бонус")
	}
	f.sacrifice.current = 80
	if f.manaPrice(&g) != 0 {
		t.Fatal("Не учтено восстановление полного щита")
	}
}

func TestAtmosphericManaHasNoDiscountWhileAffordable(t *testing.T) {
	f := fight{mana: poolBudget{current: 40}, air: atmosphericMana{threshold: 35, duration: 4}}
	g := damageGroup{id: arcID, damage: native.SkillDamage{Stats: map[string]float64{"ManaCost": 16}}}
	for range 3 {
		f.payMana(&g, f.manaPrice(&g))
	}
	if f.mana.current != 8 || f.mana.spent != 32 || f.air.activations != 1 || f.air.saved != 16 {
		t.Fatal(f.air, f.mana)
	}
	g.id = "Metadata/Items/Gems/SkillGemLightningArrow"
	if f.manaPrice(&g) != 16 {
		t.Fatal("Обычная атака не должна получать льготу")
	}
	g.automatic = true
	if f.manaPrice(&g) != 0 {
		t.Fatal("Срабатывание должно пройти")
	}
	f.now = 4
	if f.manaPrice(&g) != 16 {
		t.Fatal("Эффект должен закончиться")
	}
}

func TestPuppetMasterIndependentStacks(t *testing.T) {
	if got := stackExpectations(6, .5)[6]; got != 3-1./64 {
		t.Fatal(got)
	}
	if got := puppetStacks(1, 20, .5); got != .2 {
		t.Fatal(got)
	}
	if got := puppetStacks(100, 10, .5); got > 5 || got < 4 {
		t.Fatal(got)
	}
}

func TestHealingRunesShareDefenceWard(t *testing.T) {
	f := fight{now: 5, defence: &sharedDefence{series: defenceSeries{ward: 6}}}
	f.prepareRunes(map[string]float64{"HealingRunesInterval": 5, "HealingRunesAllies": 3, "MaxRunicWard": 100, "HealingRunesWardPct": 10, "HealingRunesHealPct": 200})
	f.healAllies()
	f.healAllies()
	if f.defence.series.ward != 0 || f.runes.spent != 6 || f.runes.healed != 12 {
		t.Fatal(f.runes)
	}
}
