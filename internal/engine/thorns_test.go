package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func thornModel(t *testing.T, ids ...string) (*Workbench, build.Model) {
	t.Helper()
	w, m := perforateModel(t)
	m.Groups[0].Gems = m.Groups[0].Gems[:1]
	for _, id := range ids {
		g := build.Gem{ID: "Metadata/Items/Gem/SupportGem" + id, Level: 1, Enabled: true}
		m.Groups[0].Gems = append(m.Groups[0].Gems, g)
		w.Gems = append(w.Gems, gem{ID: g.ID})
	}
	m.Config["incomingMelee"] = build.ConfigValue{Value: "true"}
	m.Config["enemyArmour"] = build.ConfigValue{Value: "0"}
	m.Config["incomingHits"] = build.ConfigValue{Value: "1"}
	m.Config["baseThorns"] = build.ConfigValue{Value: "20"}
	return w, m
}

func TestBarbsAfterRetaliation(t *testing.T) {
	w, m := thornModel(t, "Barbs", "QuillBurst")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1BarbsHits": 4, "Group1BarbsDamage": 80, "Group1QuillBurstHits": 3, "Group1QuillBurstDamage": 60, "Group1QuillBurstCooldown": .15, "RetaliationDPS": 2})
	assertDamageBins(t, r.CombatLog)
	m.Config["incomingMelee"] = build.ConfigValue{Value: "false"}
	clean := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FullHitDPS": clean.Stats["FullHitDPS"] + 14, "FullDPS": clean.Stats["FullDPS"] + 14})
}

func TestBarbsGearAndDefence(t *testing.T) {
	w, m := thornModel(t, "Barbs")
	delete(m.Config, "baseThorns")
	delete(m.Config, "incomingHits")
	m.Config["incomingInterval"] = build.ConfigValue{Value: "3"}
	m.Config["physicalHit"] = build.ConfigValue{Value: "1"}
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "50"}
	m.Config["enemyPhysicalReduction"] = build.ConfigValue{Value: "25"}
	m.Items[0].Raw += "\n10 to 30 Fire Thorns damage\n15 to 25 Physical Thorns damage"
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ThornsHit": 25, "RetaliationDPS": 7.5, "DefenceHits": 3, "Group1BarbsDamage": 25 * r.Stats["Group1BarbsHits"]})
	if r.Stats["Group1BarbsHits"] <= 4 {
		t.Fatal("Повторные удары не обновили число срабатываний", r.Issues)
	}
	m.Config["singleAttacker"] = build.ConfigValue{Value: "true"}
	m.Config["enemyFrozen"] = build.ConfigValue{Value: "true"}
	frozen := modelResult(t, w, m)
	if frozen.Stats["Group1BarbsHits"] != 0 || frozen.Stats["RetaliationDPS"] != 0 || frozen.Stats["FrozenAttacksPrevented"] != 3 {
		t.Fatal("От замороженной цели не было ударов", frozen.Issues)
	}
}

func TestThornsIndependentOfWeapon(t *testing.T) {
	var mods modifier.List
	mods.Add("Damage.attack", modifier.More, 500, "test")
	mods.Add("Damage.spell", modifier.Increase, 100, "test")
	mods.Add("ThornsDamage", modifier.Increase, 50, "test")
	mods.Add("ThornsIgnoreArmourChance", modifier.Base, 100, "test")
	mods.Add("ThornsBase.physical", modifier.Base, 20, "test")
	hit := (clientScenario{mods: mods}).thornDamage()
	if hit.stats["PhysicalAverage"] != 30 || hit.ignore != 1 {
		t.Fatalf("%+v", hit)
	}
	if v := hit.parts(native.Target{Armour: 900, HitsPerUse: 3}).Total(); v != 30 {
		t.Fatal(v)
	}
	for _, line := range []string{"30 to 20 physical thorns damage", "10 to 30 fire thorns damage if you have blocked recently"} {
		if len(parseProperty(line, "test", false)) != 0 {
			t.Fatal(line)
		}
	}
}

func TestThornsPartialArmourIgnore(t *testing.T) {
	h := thornHit{
		stats:  map[string]float64{"PhysicalAverage": 40, "CritChance": 50, "CritBonus": 100, "ColdAverage": 60},
		ignore: .25,
	}
	target := native.Target{Armour: 500, HitsPerUse: 3, Resist: map[string]float64{"Cold": 25}}
	want := .75*target.PhysicalHit(40, 50, 100) + .25*40 + 45
	if got := h.parts(target).Total(); math.Abs(got-want) > 1e-8 {
		t.Fatalf("Получено %v, ожидалось %v", got, want)
	}
}

func TestQuillBurstCooldown(t *testing.T) {
	f := fight{now: 1}
	b := barbSequence{interval: 1, scheduled: 2, limit: 3, repeats: 1, cooldown: .15}
	if b.charges(&f, 0) != 0 || b.charges(&f, 3) != 1 || b.charges(&f, 1) != 0 || b.remaining != 2 {
		t.Fatal(b)
	}
	f.now = 1.15
	if b.charges(&f, 1) != 1 {
		t.Fatal("Нет запуска на границе перезарядки")
	}
	f.now = 2
	if b.charges(&f, 1) != 1 || b.remaining != 2 {
		t.Fatal("Остаток складывается при повторной активации", b)
	}
}
