package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

var supportStats = rules.Group("support")

func (c *Calculator) family(id string) string {
	switch id {
	case "Metadata/Items/Gems/SupportGemMinionMeleeSplash", "Metadata/Items/Gems/SupportGemMinionMeleeSplashTwo":
		return "minionMeleeSplash"
	}
	if key := c.rules[id].Family; key != "" {
		return key
	}
	return id
}

// В импортированной сборке у поддержки может быть указано качество,
// хотя у её единственного действия нет шкалы GrantedEffectQualityStats.
func supportQuality(r *calculation.Result, g build.Gem, source string) {
	if g.Quality == 0 {
		return
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) == 1 && len(chains[0].Linked) == 0 && len(chains[0].Root.Quality) == 0 {
		if _, ok := clientmeta.SupportFor(g.ID); ok {
			diagnostic(r, "info", source+".quality", "Для этой поддержки в таблице клиента нет прибавок от качества.")
			return
		}
	}
	warnQuality(r, g, source)
}

func (c *Calculator) addSupports(m build.Model, r *calculation.Result, index int, gems []build.Gem) {
	used := map[string]bool{}
	mana, known := r.Stats["BaseManaCost"]
	lifeKnown := true
	for i, g := range gems[1:] {
		if !isSupportSlot(gems[0].ID, g) {
			continue
		}
		source := gemSource(index, i+2, g)
		supportQuality(r, g, source)
		rule, reason := c.supportRule(gems, g.ID, used)
		if reason != "" {
			warn(r, source, g.Name+" ("+g.ID+"). "+reason)
			known = known && r.Stats["LinkedLevel"] != 0
			lifeKnown = false
			continue
		}
		used[c.family(g.ID)] = true
		percent := rule.Costs[g.Level]
		if percent <= 0 {
			known = false
			lifeKnown = false
			warn(r, source, "Неизвестен множитель затрат поддержки "+g.ID+".")
			continue
		}
		mana *= float64(percent) / 100
		r.Modifiers.Add("ManaCost", modifier.More, float64(percent)-100, source)
		if r.Stats["BaseLifeCost"] > 0 {
			r.Modifiers.Add("LifeCostSupport", modifier.More, float64(percent)-100, source)
		}
		a := supportAction{m, r, source}
		a.attach(gems, i+1, rule)
	}
	countEffects(r, m)
	transferProjectiles(supportAction{m, r, "support.conditions"})
	if !lifeKnown && r.Stats["BaseLifeCost"] > 0 {
		r.Stats["LifeCostUnknown"] = 1
	}
	if known {
		setSupportedCost(r, mana)
	}
}

func setSupportedCost(r *calculation.Result, mana float64) {
	mana = r.Modifiers.Resolve("SkillCost", nil).Apply(mana, modifier.Exact)
	life := mana * r.Modifiers.Resolve("LifeInstead", nil).Base / 100
	r.Stats["ManaCost"] = math.Floor(math.Nextafter(max(0, mana-life), math.Inf(1)))
	if life > 0 {
		r.Stats["LifeCost"] = r.Modifiers.Resolve("SkillLifeCost", nil).Apply(life, modifier.Floor)
	}
}

func (a supportAction) linked(gems []build.Gem, slot int) bool {
	return a.chargeSlot(gems[slot], slot) || a.corruptingCry(gems[0], gems[slot]) || a.fateSupport(gems[0].ID, gems[slot]) || a.temporary(gems[slot]) || a.burstSlot(gems[0].ID, gems[slot].ID, slot) || childSupport(a.r, gems, slot, a.source)
}

func (a supportAction) attach(gems []build.Gem, slot int, rule clientmeta.Support) {
	m, r, source := a.m, a.r, a.source
	g := gems[slot]
	if reservedEffect(r, gems[0].ID, g.ID, source) {
		return
	}
	if a.eventSlot(gems, slot) || a.linked(gems, slot) {
		return
	}
	if r.Stats["LinkedLevel"] > 0 && linkedSupport(r, g, source) {
		return
	}
	if a.skillSupport(gems[0].ID, g) {
		return
	}
	if len(rule.Effects) == 0 && a.apply(g.ID, g.Level) {
		return
	}
	applySupport(r, source, g, rule, m.Config["enemyBleeding"].Value == "true")
}

func (c *Calculator) supportRule(gems []build.Gem, id string, used map[string]bool) (clientmeta.Support, string) {
	rule, ok := c.rules[id]
	if reason := gamedata.UnobtainableReason(id); reason != "" {
		return rule, reason
	}
	switch {
	case c.unavailable[id]:
		return rule, "Служебная запись клиента недоступна для выбора."
	case !ok:
		return rule, "Нет условий поддержки в таблицах клиента."
	}
	if reason := companionMismatch(gems, id, rule); reason != "" {
		return rule, reason
	}
	_, nested := socketedAttack(gems)
	switch {
	case !nested && !rule.Matches(gems[0].ID):
		return rule, "Тип умения не соответствует требованиям поддержки."
	case used[c.family(id)]:
		return rule, "Повторная поддержка этой группы не учтена."
	default:
		return rule, ""
	}
}

func supportLimitation(id string) string {
	switch id {
	case "Metadata/Items/Gems/SupportGemFontofRage":
		return "Купель свирепости не рассчитана. В параметрах камня есть радиус, но нет величины восстановления свирепости."
	case "Metadata/Items/Gem/SupportGemTangmazuLineage", "Metadata/Items/Gem/SupportGemTimerot":
		return "В описании клиента эта поддержка помечена как неиспользуемая. Эффект пропущен. " + id
	}
	return "В оценке урона не учтён эффект поддержки " + id + "."
}

func applySupport(r *calculation.Result, source string, g build.Gem, rule clientmeta.Support, bleeding bool) {
	if len(rule.Effects) == 0 {
		warn(r, source, supportLimitation(g.ID))
		return
	}
	switch g.ID {
	case "Metadata/Items/Gems/SupportGemSplinterTwo", "Metadata/Items/Gems/SupportGemSplinterThree":
		warn(r, source, "Учтён заряд выносливости при полном разрушении брони. Доля физического урона для разрушения отсутствует в таблице этого снимка.")
	}
	if rule.Effects["openWound"] > 0 {
		assumption(r, source, "Влияние открытой раны оценено по средней длительности кровотечения на цели. Бонус относится к физическому урону.")
	}
	if rule.Effects["extraProjectiles"] > 0 {
		assumption(r, source+".projectiles", "Дополнительные снаряды учтены в количестве. Для одной цели рассчитано одно попадание, без перекрытий.")
	}
	if rule.Effects["noElementalAilments"] > 0 {
		r.Stats["ElementalFocus"] = 1
	}
	for _, s := range supportStats {
		if !bleeding && s.Condition == "bleeding" {
			continue
		}
		if value, ok := rule.Effects[s.Key]; ok {
			r.Modifiers.Add(s.Stat, s.Kind, s.Apply(value), source)
		}
	}
}

func supportLabel(key string, value float64) string {
	switch key {
	case "rageStrike", "echoes", "bonusBolts", "extraProjectiles", "extraPoison", "minionLevel", "living", "static", "shockExposure", "seals", "lightningLevel":
		return fmt.Sprintf(" %+g", value)
	case "noElementalAilments", "wetShock", "noCrit", "noBleed", "ignoreFire", "retainLifeLeech", "elementalManaLeech", "noChargeSpend":
		return ""
	default:
		return fmt.Sprintf(" %+g%%", value)
	}
}

func supportLines(id string, level int) []string {
	rule, ok := clientmeta.SupportFor(id)
	if !ok {
		return nil
	}
	var lines []string
	if cost := rule.Costs[level]; cost > 0 {
		lines = append(lines, fmt.Sprintf("Множитель затрат — %d%%", cost))
	}
	for _, s := range supportStats {
		value, ok := rule.Effects[s.Key]
		if !ok {
			continue
		}
		label := s.Label + supportLabel(s.Key, s.Apply(value))
		lines = append(lines, label)
	}
	return lines
}

func (a supportAction) skillSupport(skill string, g build.Gem) bool {
	if sealSupport(a.m, a.r, g, a.source) || attackSupport(a.r, g, a.source, skill) {
		return true
	}
	return a.breachReturn(g) || applyLimitSupport(a.r, skill, g, a.source)
}
