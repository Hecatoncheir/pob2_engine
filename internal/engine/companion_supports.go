package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

const noMinionTypes = "Поддержка не может использовать типы атак приспешника и не подходит самому умению призыва."

// У самого призыва остаются собственные поддержки, например на резерв.
// У наёмника проверяем выбранную атаку вместо служебной UnloadAmmo.
func companionMismatch(gems []build.Gem, id string, rule clientmeta.Support) string {
	base := gems[0].ID
	if !clientmeta.HasTag(base, "CreatesCompanion") || rule.MatchesRoot(base) || matchesCasterSpell(gems, rule) {
		return ""
	}
	if clientmeta.IgnoresMinionTypes(id) {
		return noMinionTypes
	}
	if attack, ok := socketedAttack(gems); ok && !rule.Matches(attack.ID) {
		return "Вложенная атака компаньона не соответствует требованиям поддержки."
	}
	return ""
}

func socketedAttack(gems []build.Gem) (build.Gem, bool) {
	base := gems[0].ID
	if base == mercenaryGem || base == squireGem {
		for _, g := range gems[1:] {
			if g.Enabled && !isSupportSlot(base, g) {
				return g, true
			}
		}
	}
	return build.Gem{}, false
}

func (c *Calculator) disabledGem(gems []build.Gem, g build.Gem) string {
	if reason := gamedata.UnobtainableReason(g.ID); reason != "" {
		return reason + " Эффект пропущен."
	}
	if c.unavailable[g.ID] {
		return "Служебная запись клиента не участвует в расчёте."
	}
	if rule, ok := c.rules[g.ID]; ok {
		return companionMismatch(gems, g.ID, rule)
	}
	return ""
}
