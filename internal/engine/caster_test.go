package engine

import (
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func casterModel(t *testing.T, id string) (*Workbench, build.Model) {
	t.Helper()
	w, m := rotationModel(t)
	nova := rotationGem("SkillGemIceNova", 10)
	w.Gems = append(w.Gems, gem{ID: id}, gem{ID: nova.ID, Damage: map[int][]any{10: {"cold", 34., 51.}}})
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}, nova}
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "10"}, "minionCount": {Value: "2"}}
	return w, m
}

func TestCasterQueue(t *testing.T) {
	w, m := casterModel(t, demonMagusGem)
	m.Config["hitsPerUse"] = build.ConfigValue{Value: "3"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"Group1MinionCount": 1, "Group1CasterSlot2Hits": 10, "Group1CasterSlot2ManaCost": 12,
		"FullMinionDPS": 54.88, "FullDPS": 54.88, "RotationManaSpent": 120,
	})
	if r.Stats["TriggeredDPS"] != 0 || slices.ContainsFunc(r.Issues, pending) {
		t.Fatal(r.Issues)
	}
	m.Groups[0].Gems = append(m.Groups[0].Gems, rotationGem("SkillGemFireball", 10))
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"Group1CasterSpells": 2, "Group1CasterSlot2Hits": 1, "Group1CasterSlot3Starts": 1, "Group1CasterSlot3Hits": 0,
		"Group1Uses": 1, "FullDPS": 30.8, "RotationManaSpent": 29,
	})
	m.Groups[0].Gems[1].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"Group1CasterSpells": 1, "Group1CasterSlot3Hits": 1, "RotationManaSpent": 34,
	})
	m.Groups[0].Gems[2].Enabled = false
	empty := modelResult(t, w, m)
	checkValues(t, empty, map[string]float64{"ChainLevel": 10, "LinkedActions": 1})
	if empty.Stats["FullDPS"] != 0 || !slices.ContainsFunc(empty.Issues, func(i build.Issue) bool { return i.Code == "missing" }) {
		t.Fatal(empty.Issues)
	}
}

func TestCasterReservationAndQuality(t *testing.T) {
	w, m := casterModel(t, deadRingerGem)
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"SpiritReserved": 100, "Group1CasterSlot2Hits": 7, "Group1CasterSlot2CastSeconds": 1 / .7, "FullDPS": 33.712, "RotationManaSpent": 84,
	})
	m.Groups[0].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 40.376})
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || r.Stats["RotationManaSpent"] != 0 || r.Stats["SpiritReservationDeficit"] != 100 {
		t.Fatal(r.Issues)
	}
}

func TestCasterManaAndRepeats(t *testing.T) {
	w, m := casterModel(t, demonMagusGem)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	m.Groups[0].Gems = append(m.Groups[0].Gems, rotationGem("SupportGemSpellEcho", 1))
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1CasterSlot2Hits": 2, "Group1CasterSlot2Uses": 1, "Group1CasterSlot2Starts": 2, "RotationManaSpent": 36})
	m.Groups[0].Gems = m.Groups[0].Gems[:2]
	m.Config["initialMana"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1CasterSlot2Hits": 0, "Group1CasterSlot2ManaWaits": 1, "FullDPS": 0})
}

func TestCasterCooldown(t *testing.T) {
	g := &damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"Speed": 2, "Cooldown": 3, "ManaCost": 5}}}
	f := fight{seconds: 4, mana: poolBudget{cap: 10, current: 10}, casters: []*spellCaster{{spells: []*damageGroup{g}}}}
	for _, at := range []float64{0, .5, 3, 3.5} {
		if next := f.casters[0].ready; next != at {
			t.Fatalf("Действие в %v, ожидалось в %v", next, at)
		}
		f.now = at
		f.castMinions()
	}
	if g.strikes != 2 || f.mana.spent != 10 {
		t.Fatal(g.strikes, f.mana.spent)
	}
}

func TestCasterScope(t *testing.T) {
	w, m := casterModel(t, deadRingerGem)
	gems := m.Groups[0].Gems
	if _, reason := w.supportRule(gems, rapidID, nil); reason != "" {
		t.Fatal(reason)
	}
	if _, reason := w.supportRule(gems[:1], rapidID, nil); reason == "" {
		t.Fatal("Поддержка чар без чар")
	}
	var mods modifier.List
	mods.Add("MinionGemLevel", modifier.Base, 3, "item")
	mods.Add("Damage.spell", modifier.Increase, 100, "hero")
	mods.Add("MinionDamage", modifier.Increase, 40, "minion")
	q, _ := sequenceOf(leveledSummon(gems, mods))
	v := casterModifiers(q, mods, 1, "caster")
	if q.level != 13 || v.Resolve("Damage", modifier.Scope{"spell": true}).Increased != 40 {
		t.Fatal(q.level, v)
	}
}

func TestCasterSingleReservation(t *testing.T) {
	w, m := casterModel(t, deadRingerGem)
	m.Groups = append(m.Groups, m.Groups[0])
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SpiritReserved": 100, "FullMinionDPS": 33.712})
	if !m.Groups[1].Enabled || !slices.ContainsFunc(r.Issues, pending) {
		t.Fatal(r.Issues)
	}
}

func TestCasterSupportPreview(t *testing.T) {
	w, m := casterModel(t, demonMagusGem)
	before, err := w.hitDPS(t.Context(), m, true)
	if err != nil || before == nil {
		t.Fatal(err)
	}
	variant, err := w.variant(t.Context(), m, before, rapidID, true)
	if err != nil || variant.After == nil || *variant.After <= *before {
		t.Fatal(variant.Error, err)
	}
}
