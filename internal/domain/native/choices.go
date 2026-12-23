package native

import (
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Несколько строк со знаком • здесь описывают один выбор в данных GGG.
// Отсутствие выбора и явное отключение флажка различаются.
var passiveChoices = []struct {
	lines        []string
	key, yes, no string
}{
	{[]string{"• Projectiles deal 0% more Hit damage to targets in the first 3.5 metres of their movement, scaling up with distance travelled to reach 20% after 7 metres",
		"• Projectiles deal 20% more Hit damage to targets in the first 3.5 metres of their movement, scaling down with distance travelled to reach 0% after 7 metres"}, "farProjectiles", "ProjectileFar", "ProjectileNear"},
	{[]string{"Grants Skill: <underline>{Into The Shadows}",
		"• Deflected Hits do not break Stealth / Grants Skill: <underline>{Into The Shadows}",
		"• Deflect all Hits while in Stealth / Grants Skill: <underline>{Into The Shadows}",
		"Your supernaturally enhanced reflexes allow you to turn the tables on enemies. This Skill is automatically Triggered when you are Hit, causing you to enter Stealth, create a Shade, and dull the senses of enemies around you, reducing their ability to detect you as if they were Blinded."}, "deflectInStealth", "StealthDeflect", "KeepStealth"},
}

func (n *Node) choiceEffects(flags Conditions) modifier.List {
	if n.Unknown == 0 {
		return nil
	}
	if n.Position == 60287 && slices.Equal(n.Lines, []string{
		"• +2 to Level of all Skills with a Strength requirement",
		"• +2 to Level of all Skills with a Dexterity requirement",
		"• +2 to Level of all Skills with an Intelligence requirement",
	}) {
		n.Unknown--
		var result modifier.List
		result.Add("ImplantedSkillLevels", modifier.Base, 2, "tree.60287")
		return result
	}
	if n.Position == 16433 && len(n.Lines) == 0 {
		// У родителя нет своего бонуса. Выбранный бесплатный дочерний узел задаёт и старт, и очки.
		n.Unknown--
		return nil
	}
	if options, ok := numberedChoices[n.Position]; ok && slices.Equal(n.Lines, options.lines) {
		return n.numberedChoice(flags, options)
	}
	return n.toggleChoice(flags)
}

func (n *Node) toggleChoice(flags Conditions) modifier.List {
	for _, v := range passiveChoices {
		if !slices.Equal(n.Lines, v.lines) {
			continue
		}
		n.Unknown--
		on, ok := flags[v.key]
		if !ok {
			n.Missing = append(n.Missing, v.key)
			return nil
		}
		stat := v.no
		if on {
			stat = v.yes
		}
		var result modifier.List
		result.Add(stat, modifier.Base, 1, fmt.Sprintf("tree.%d", n.Position))
		return result
	}
	return nil
}

type numberedChoice struct {
	key          string
	stats, lines []string
}

var numberedChoices = map[int]numberedChoice{
	57008: {"defensiveStyle", []string{"RageDeferral", "OverflowLeech", "FreshDeflect"}, []string{"• Prevent 0.5% of Life Loss from Hits per Rage, up to a maximum of 50%, then lose\nthat much Life over 4 seconds / 30% less effects of Rage",
		"• Life Leech can Overflow maximum Life / 80% less amount of Life Leeched while on Full Life",
		"• Deflect Hits you take if you haven't Deflected Recently / Deflecting grants a Frenzy Charge if you haven't Deflected Recently"}},
	3781: {"chaosWeave", []string{"ChaosIgnite", "ChaosFreeze", "ChaosShock", "Unravelling"}, []string{"• Chaos Damage from Hits also Contributes to Flammability and Ignite Magnitudes",
		"• Chaos Damage from Hits also Contributes to Freeze Buildup",
		"• Chaos Damage from Hits also Contributes to Shock Chance",
		"• Grants Unravelling"}},
}

func (n *Node) numberedChoice(flags Conditions, options numberedChoice) modifier.List {
	n.Unknown--
	for i, stat := range options.stats {
		if !flags[fmt.Sprintf("%s%d", options.key, i+1)] {
			continue
		}
		var mods modifier.List
		mods.Add(stat, modifier.Base, 1, fmt.Sprintf("tree.%d", n.Position))
		return mods
	}
	n.Missing = append(n.Missing, options.key)
	return nil
}
