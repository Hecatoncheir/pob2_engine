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
	{[]string{"• Can Allocate Passive Skills from the Sorceress's starting point",
		"• Can Allocate Passive Skills from the Warrior's starting point"}, "warriorStart", "WarriorStart", "SorceressStart"},
}

func (n *Node) choiceEffects(flags Conditions) modifier.List {
	if n.Unknown == 0 {
		return nil
	}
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
