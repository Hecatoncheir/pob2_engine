package native

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Правила для свойств, требующих расчёта серии ударов или параметров теней.
var bladePercent = map[string]string{
	"increased Shade duration":                           "ShadeDuration",
	"increased maximum Runic Ward":                       "RunicWard",
	"increased Light Radius":                             "LightRadius",
	"increased Projectile Speed while wielding a Dagger": "ProjectileSpeed",
	"Chance to build an additional Combo on Hit":         "ComboChance",
	"increased Area of Effect for Attacks":               "AttackArea",
}
var bladeNumber = regexp.MustCompile(`^([0-9]+)% (.+)$`)
var shadeLife = regexp.MustCompile(`^Shades have ([0-9]+)% increased maximum Life$`)
var shadowBonus = regexp.MustCompile(`^\+([0-9]+) to (Shade Limit|Maximum Darkness)$`)

func bladeLine(line string) (string, string, float64) {
	if a := bladeNumber.FindStringSubmatch(line); a != nil && bladePercent[a[2]] != "" {
		v, _ := strconv.ParseFloat(a[1], 64)
		return bladePercent[a[2]], modifier.Increase, v
	}
	if a := shadeLife.FindStringSubmatch(line); a != nil {
		v, _ := strconv.ParseFloat(a[1], 64)
		return "ShadeLife", modifier.Increase, v
	}
	if a := shadowBonus.FindStringSubmatch(line); a != nil {
		v, _ := strconv.ParseFloat(a[1], 64)
		return map[string]string{"Shade Limit": "ShadeLimit", "Maximum Darkness": "MaxDarkness"}[a[2]], modifier.Base, v
	}
	return sharedBladeLine(line)
}

func sharedBladeLine(line string) (string, string, float64) {
	switch line {
	case "• Chosen Skill has 100% increased Runic Ward Cost Efficiency and no Reservation":
		return "KalguurEfficiency", modifier.Increase, 100
	case "• Grants Skill: <underline>{Leylines}", "• Grants Skill: <underline>{Remnants of Kalguur}", "• Grants Skill: <underline>{Conductive Runes}", "• Grants Skill: <underline>{Fragments Of The Past}":
		return "KalguurGrant", modifier.Base, 1
	case "Grants Skill: <underline>{Scapegoat}":
		return "Scapegoat", modifier.Base, 1
	case "10% increased Critical Hit Chance against targets that are on Low Life":
		return "CritLowLife", modifier.Increase, 10
	case "Recover 10 Mana when you Kill an Enemy with a Critical Hit":
		return "ManaOnCriticalKill", modifier.Base, 10
	case "25% chance for Damage of Enemies Hitting you to be Unlucky":
		return "IncomingUnlucky", modifier.Base, 25
	case "Non-Instant Skills with Cooldowns have +1 Cooldown Use":
		return "ExtraCooldownUses", modifier.Base, 1
	case "Skills lose Combo 20% slower":
		return "ComboLoss", modifier.More, -20
	case "+0.4 metres to Melee Strike Range with Daggers":
		return "DaggerReach", modifier.Base, .4
	case "• +1 to maximum Runic Ward per 5 Armour and Evasion on Equipped Body Armour":
		return "WardFromDefence", modifier.Base, 1
	case "• +2 to maximum Runic Ward per 5 Energy Shield on Equipped Body Armour":
		return "WardFromShield", modifier.Base, 2
	case "20% of Damage from Hits is taken from your nearest Shade's Life before you":
		return "ShadeIntercept", modifier.Base, 20
	case "You Recoup 10% of damage taken by your Shades as Life":
		return "ShadeRecoup", modifier.Base, 10
	}
	key, kind, val := hazardLine(line)
	switch key {
	case "BlindEffect", "Damage.ambush", "ShieldPerTwelveEvasion", "BodyEvasion", "EnemyBlindCrit", "StolenSight", "LifeOnKillPct":
		return key, kind, val
	}
	return "", "", 0
}

func (n *Node) blades() modifier.List {
	var result modifier.List
	for _, line := range n.Lines {
		if n.Unknown <= 0 {
			break
		}
		key, kind, val := bladeLine(line)
		if key != "" {
			result.Add(key, kind, val, fmt.Sprintf("tree.%d", n.Position))
			n.Unknown--
		}
	}
	return result
}
