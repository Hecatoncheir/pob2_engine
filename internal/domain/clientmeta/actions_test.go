package clientmeta

import "testing"

func TestActionLinks(t *testing.T) {
	const gem = "Metadata/Items/Gems/SkillGem"
	root, hit, ok := LinkedAttack(gem + "ConcussiveTrap")
	if !ok || root.Has("Hit") || !hit.Has("Hit") || !root.Parts[0].Has("base_deal_no_damage") || root.Cooldown[20] != [2]int{3, 6000} {
		t.Fatal(root.ID, hit.ID)
	}
	if len(hit.Parts) != 3 || hit.Parts[1].Damage[20] != 121700 {
		t.Fatal("Нет шкалы взрыва по заморозке")
	}
	_, ice, ok := LinkedAttack(gem + "FreezingTrap")
	if !ok || ice.ID != "FreezingTrapPlayer" || len(Actions(gem + "FreezingTrap")[0].Linked) != 2 {
		t.Fatal("Осколки и удар не разделены")
	}
	if _, _, ok = LinkedAttack(gem + "Frostbolt"); ok {
		t.Fatal("Чары не бросают ловушку")
	}
}

func TestActionSupportTags(t *testing.T) {
	const id = "Metadata/Items/Gems/SkillGemConcussiveTrap"
	accepted := Support{Required: []string{"Attack", "Hit", "AND"}}
	invalid := Support{Required: []string{"ThrowsTrap", "Hit", "AND"}}
	if !accepted.Matches(id) || invalid.Matches(id) {
		t.Fatal("Смешаны признаки разных действий")
	}
	accepted.Excluded = []string{"TriggeredByTrap"}
	if accepted.Matches(id) {
		t.Fatal("Исключение связанного эффекта не сработало")
	}
}
