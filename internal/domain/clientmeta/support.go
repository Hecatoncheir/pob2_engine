package clientmeta

import (
	"maps"
	"slices"
)

type Support struct {
	Required, Excluded []string
	Costs              map[int]int
	Family             string
	Effects            map[string]float64
}

func Supports() map[string]Support { return maps.Clone(data.Supports) }

func (s Support) Matches(skill string) bool {
	for _, chain := range Actions(skill) {
		for _, action := range chain.Linked {
			if len(action.Tags) > 0 && matchTags(s.Required, action.Tags, true) && !matchTags(s.Excluded, action.Tags, false) {
				return true
			}
		}
	}
	tags, ok := data.Tags[skill]
	if !ok {
		return len(s.Required)+len(s.Excluded) == 0
	}
	return matchTags(s.Required, tags, true) && !matchTags(s.Excluded, tags, false)
}

// В таблицах клиента операторы следуют после операндов. Отдельные условия
// в конце списка задают альтернативы, например Hit и DamageOverTime.
func matchTags(tokens, tags []string, empty bool) bool {
	if len(tokens) == 0 {
		return empty
	}
	var stack []bool
	for _, token := range tokens {
		switch token {
		case "AND", "OR":
			n := len(stack)
			if n < 2 {
				return !empty
			}
			stack[n-2] = combine(token, stack[n-2], stack[n-1])
			stack = stack[:n-1]
		case "NOT":
			if len(stack) == 0 {
				return !empty
			}
			stack[len(stack)-1] = !stack[len(stack)-1]
		default:
			stack = append(stack, slices.Contains(tags, token))
		}
	}
	return slices.Contains(stack, true)
}

func combine(op string, a, b bool) bool {
	if op == "AND" {
		return a && b
	}
	return a || b
}

func SupportFor(id string) (Support, bool) { s, ok := data.Supports[id]; return s, ok }
