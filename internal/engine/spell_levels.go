package engine

import (
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Формулировки stat_descriptions.csd из клиента 27615557 и краткая запись редактора.
var spellLevels = map[string]string{
	"to level of all spell skills":               "SpellLevel",
	"to level of all fire spell skills":          "FireSpellLevel",
	"to level of all cold spell skills":          "ColdSpellLevel",
	"to level of all lightning spell skills":     "LightningSpellLevel",
	"to level of all chaos spell skills":         "ChaosSpellLevel",
	"to level of all physical spell skills":      "PhysicalSpellLevel",
	"to level of all corrupted spell skill gems": "CorruptedSpellLevel",
	"к уровню всех чар":                          "SpellLevel",
	"к уровню всех чар огня":                     "FireSpellLevel",
	"к уровню всех чар холода":                   "ColdSpellLevel",
	"к уровню всех чар молнии":                   "LightningSpellLevel",
	"к уровню всех чар хаоса":                    "ChaosSpellLevel",
	"к уровню всех физических чар":               "PhysicalSpellLevel",
	"к уровню всех оскверненных чар":             "CorruptedSpellLevel",
	"к уровню всех осквернённых чар":             "CorruptedSpellLevel",
}

func spellLevelProperty(key string) string {
	if strings.HasPrefix(key, "к уровню всех ") {
		key = strings.Replace(key, "камней умений ", "", 1)
		key = strings.Replace(key, "умений ", "", 1)
	}
	return spellLevels[key]
}

func spellLevelBonus(g build.Gem, mods modifier.List) int {
	if !clientmeta.HasTag(g.ID, "Spell") {
		return 0
	}
	bonus := mods.Resolve("SpellLevel", nil).Base
	if g.Corrupted {
		bonus += mods.Resolve("CorruptedSpellLevel", nil).Base
	}
	for _, tag := range []string{"Fire", "Cold", "Lightning", "Chaos", "Physical"} {
		if clientmeta.HasTag(g.ID, tag) {
			bonus += mods.Resolve(tag+"SpellLevel", nil).Base
		}
	}
	return int(bonus)
}

// Для вложенного проклятия нет отдельного прохода расчёта основной группы.
// Вызывается один раз для исходного уровня камня из документа.
func equippedSpellLevel(g build.Gem, mods modifier.List) int {
	level := g.Level + spellLevelBonus(g, mods)
	for _, tag := range []string{"Fire", "Cold", "Lightning", "Chaos", "Physical", "Attack", "Aura", "Curse"} {
		if clientmeta.HasTag(g.ID, tag) {
			level += int(mods.Resolve(tag+"SkillLevel", nil).Base)
		}
	}
	return max(1, level)
}

// Уровни нужны до выбора части умения, цены, резерва и действий других групп.
// Каждая группа рассчитывается по собственной копии исходного документа.
func withSpellLevels(m build.Model, r *calculation.Result) build.Model {
	// Пассивы попадания добавятся позже. Уровень выбирает строку данных до расчёта самого умения.
	mods := r.Modifiers
	if fire := earlyPassives(m).Resolve("FireSkillLevel", nil).Base; fire > 0 {
		mods = slices.Clone(mods)
		mods.Add("FireSkillLevel", modifier.Base, fire, "tree.fireLevel")
	}
	if !slices.ContainsFunc(mods, func(v modifier.Modifier) bool {
		return strings.HasSuffix(v.Stat, "SkillLevel") || strings.HasSuffix(v.Stat, "SpellLevel")
	}) {
		return m
	}
	m.Groups = slices.Clone(m.Groups)
	for i, group := range m.Groups {
		if !included(group, true) {
			continue
		}
		g := group.Gems[0]
		level := equippedSpellLevel(g, mods)
		bonus := level - g.Level
		if bonus == 0 {
			continue
		}
		g.Level = level
		m.Groups[i].Gems = slices.Clone(group.Gems)
		m.Groups[i].Gems[0] = g
		if i+1 == m.MainGroup {
			reportSkillLevel(r, g, bonus, i+1)
		}
	}
	return m
}

func reportSkillLevel(r *calculation.Result, g build.Gem, bonus, index int) {
	r.Stats["SkillLevelBonus"] = float64(bonus)
	if clientmeta.HasTag(g.ID, "Spell") {
		r.Stats["SpellLevelBonus"] = float64(bonus)
	}
	r.Stats["EffectiveGemLevel"] = float64(g.Level)
	if g.Level > 40 {
		warn(r, gemSource(index, 1, g), "Итоговый уровень умения выше 40. В таблицах клиента нет такого уровня.")
	}
}
