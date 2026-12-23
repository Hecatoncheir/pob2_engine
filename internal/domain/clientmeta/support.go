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
	return s.MatchesRoot(skill)
}

// MatchesRoot проверяет только действие владельца камня.
func (s Support) MatchesRoot(skill string) bool {
	tags, ok := data.Tags[skill]
	if !ok {
		return len(s.Required)+len(s.Excluded) == 0
	}
	if slices.Equal(s.Required, []string{"CreatesMinion", "Strike", "AND"}) && slices.Contains(tags, "CreatesMinion") {
		return minionStrikes(skill) && !matchTags(s.Excluded, tags, false)
	}
	return matchTags(s.Required, tags, true) && !matchTags(s.Excluded, tags, false)
}

// MonsterVarieties → GrantedEffects → ActiveSkills, клиент 27615557.
// У MinionMeleeBow общий набор типов с MinionMeleeStep, но скелет-стрелок
// использует лук. Не приписываем его снаряду удар ближнего боя.
func minionStrikes(id string) bool {
	for _, chain := range Actions(id) {
		switch chain.Root.ID {
		case "RaiseZombiePlayer", "SummonSkeletalReaversPlayer", "SummonSkeletalWarriorsPlayer", "SummonSkeletalBrutesPlayer":
			return true // MinionMeleeStep
		case "RagingSpiritsPlayer":
			return RagingSpirit().Basic.ID == "MinionMeleeStep"
		}
		if actor, ok := Creature(chain.Root.ID); ok {
			return actor.Basic.ID == "MinionMelee" || actor.Basic.ID == "MeleeAtAnimationSpeedWolfPackleader"
		}
	}
	return false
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
