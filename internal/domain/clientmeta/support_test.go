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
