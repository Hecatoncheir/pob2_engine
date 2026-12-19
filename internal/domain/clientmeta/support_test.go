package clientmeta

import "testing"

func TestTagExpressions(t *testing.T) {
	tags := []string{"Attack", "Hit", "Bow"}
	for _, v := range []struct {
		expr []string
		want bool
	}{
		{[]string{"Hit", "Spell", "AND"}, false},
		{[]string{"Attack", "Spell", "OR", "Hit", "AND"}, true},
		{[]string{"Spell", "Attack"}, true},
		{[]string{"Attack", "Bow", "NOT", "AND"}, false},
		{[]string{"Spell", "Attack", "Spell", "NOT", "AND"}, true},
		{[]string{"AND"}, false},
	} {
		if matchTags(v.expr, tags, true) != v.want {
			t.Fatal(v.expr)
		}
	}
}

func TestMinionStrikeRequirements(t *testing.T) {
	const prefix = "Metadata/Items/Gems/"
	for _, rank := range []string{"", "Two"} {
		rule, ok := SupportFor(prefix + "SupportGemMinionMeleeSplash" + rank)
		if !ok || rule.Costs[1] != 110 {
			t.Fatal("Нет правила из GrantedEffectsPerLevel")
		}
		for _, skill := range []string{"SkeletalReaver", "SkeletalWarriorWeaponSkill", "RaiseZombie", "SkeletalBrute", "AzmerianWolf"} {
			if !rule.Matches(prefix + "SkillGem" + skill) {
				t.Errorf("Не учтён удар приспешника %s", skill)
			}
		}
		for _, skill := range []string{"SkeletalFrostMage", "SkeletalArsonist", "IceStrike", "SkeletalSniper", "SkeletalWarrior"} {
			if rule.Matches(prefix + "SkillGem" + skill) {
				t.Errorf("Ложное совпадение %s", skill)
			}
		}
	}
	if (Support{Required: []string{"Strike"}}).Matches(prefix + "SkillGemSkeletalReaver") {
		t.Error("Тип удара перенесён с приспешника на героя")
	}
}
