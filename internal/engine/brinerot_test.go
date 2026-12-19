package engine

import (
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestBrinerotDurabilityAndWeapon(t *testing.T) {
	w, m := maceBuild(t)
	g := build.Gem{ID: "Metadata/Items/Gems/SkillGemBrinerotConduit", Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: g.ID})
	m.Groups[0].Gems = []build.Gem{g}
	with := modelResult(t, w, m)
	if with.Stats["BrinerotDurability"] != 10 {
		t.Fatal("Не показана прочность проводника", with.Stats["BrinerotDurability"])
	}
	unsupported := false
	for _, issue := range with.Issues {
		if issue.Code == "missing" && strings.Contains(issue.Message, "воинское оружие") {
			t.Fatal("Булава подходит для проводника", issue)
		}
		unsupported = unsupported || issue.Code == "unsupported" && strings.Contains(issue.Path, g.ID)
	}
	if unsupported {
		t.Fatal("Без внешних контактов проводник остаётся неактивным", with.Issues)
	}
	m.Groups[0].Gems[0].Quality = 19
	if r := modelResult(t, w, m); r.Stats["BrinerotDurability"] != 13 {
		t.Fatal("Число ударов должно быть целым", r.Stats["BrinerotDurability"])
	}
	m.Groups[0].Gems[0].Quality = 20
	quality := modelResult(t, w, m)
	if quality.Stats["BrinerotDurability"] != 14 {
		t.Fatal("Качество должно увеличивать число ударов по проводнику", quality.Stats["BrinerotDurability"])
	}
	m.Items[0].Raw = ""
	without := modelResult(t, w, m)
	for _, issue := range without.Issues {
		if issue.Code == "missing" && strings.Contains(issue.Message, "воинское оружие") {
			return
		}
	}
	t.Fatal("Не сообщено об отсутствии требуемого оружия", without.Issues)
}

func TestBrinerotMartialWeaponFamilies(t *testing.T) {
	for _, tc := range []struct {
		id   string
		want bool
	}{
		{"Metadata/Items/Weapons/OneHandWeapons/OneHandMaces/Mace1", true},
		{"Metadata/Items/Weapons/TwoHandWeapons/Bows/Bow1", true},
		{"Metadata/Items/Weapons/TwoHandWeapons/Crossbows/Crossbow1", true},
		{"Metadata/Items/Weapons/OneHandWeapons/Wands/Wand1", false},
	} {
		w := equipment{definition: baseItem{Item: clientmeta.Item{ID: tc.id}}, weapon: &weaponStats{Speed: 1}}
		if got := martialWeapon(w); got != tc.want {
			t.Errorf("%s: %v, ожидалось %v", tc.id, got, tc.want)
		}
		w.unverified = true
		if martialWeapon(w) {
			t.Errorf("Непроверенный предмет %s не подтверждает тип оружия", tc.id)
		}
	}
}
