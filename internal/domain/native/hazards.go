package native

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Правила сопоставляются с текстом GGG. При смене механики незнакомая
// строка остаётся в отчёте даже при совпадающем идентификаторе узла.
var hazardPercent = map[string]string{
	"increased Blind Effect":                                                                 "BlindEffect",
	"increased chance to inflict Ailments":                                                   "AilmentChance",
	"increased Chill Duration on Enemies":                                                    "ChillDuration",
	"increased Magnitude of Chill you inflict":                                               "ChillMagnitude",
	"increased Trap Damage":                                                                  "Damage.trap",
	"increased Hazard Damage":                                                                "Damage.hazard",
	"increased Attack Area Damage":                                                           "Damage.attackArea",
	"increased Cooldown Recovery Rate for throwing Traps":                                    "CooldownRecovery",
	"increased Hazard Area of Effect":                                                        "TrapArea",
	"increased Area of Effect for Attacks":                                                   "TrapArea",
	"increased Freeze Buildup":                                                               "FreezeBuildup",
	"increased Damage with Hits against Frozen Enemies":                                      "Damage.frozen",
	"increased Elemental Damage if you've Chilled an Enemy Recently":                         "Damage.recentChill",
	"increased Damage with Ambushing Skills":                                                 "Damage.ambush",
	"increased Damage for each Hazard triggered in the last 8 seconds, up to 50%":            "RecentHazard",
	"increased Life Regeneration rate per Hazard Triggered in the past 8 seconds, up to 30%": "HazardLifeRegen",
	"increased Mana Regeneration rate per Hazard Triggered in the past 8 seconds, up to 30%": "HazardManaRegen",
}

func hazardLine(line string) (string, string, float64) {
	if number, tail, ok := strings.Cut(line, "% "); ok {
		if v, err := strconv.Atoi(number); err == nil && hazardPercent[tail] != "" {
			return hazardPercent[tail], modifier.Increase, float64(v)
		}
	}
	switch line {
	case "6% increased Life Recovery rate":
		return "LifeRecovery", modifier.Increase, 6
	case "Hits ignore non-negative Elemental Resistances of Frozen Enemies":
		return "IgnoreFrozenResists", modifier.Base, 1
	case "Enemies Blinded by you have 30% reduced Critical Hit Chance":
		return "EnemyBlindCrit", modifier.Increase, -30
	case "You have Stolen Sight while a Blinded enemy is in your Presence":
		return "StolenSight", modifier.Base, 1
	case "10% chance per Ailment on Enemies you kill to gain a Cooldown use of your Traps":
		return "TrapUsePerAilment", modifier.Base, 10
	case "You secretly entered the Lord's Labyrinth, taking its defences for your own:\n• Trigger Dart Traps when one of your Hazards detonate":
		return "DartsOnHazard", modifier.Base, 1
	case "Grants Skill: <underline>{Dart Traps}":
		return "GrantedDarts", modifier.Base, 1
	case "Non-Persistent Area Fire Skills are Detonators":
		return "FireDetonator", modifier.Base, 1
	case "50% reduced effect of Withered on you":
		return "SelfWitherEffect", modifier.Increase, -50
	case "Electrocute you inflict with Hazards can be Consumed an additional time":
		return "ExtraElectrocuteUses", modifier.Base, 1
	case "30% increased Evasion Rating if Stealth has broken Recently":
		return "EvasionAfterStealth", modifier.Increase, 30
	case "6% increased Movement Speed while in Stealth":
		return "StealthSpeed", modifier.Increase, 6
	case "Skills which Throw Traps have +1 Cooldown Use", "Non-Instant Skills with Cooldowns have +1 Cooldown Use":
		return "TrapUses", modifier.Base, 1
	case "+1 to Level of all Trap Skills":
		return "TrapLevel", modifier.Base, 1
	case "+1 to Trap Limit":
		return "TrapLimitBonus", modifier.Base, 1
	case "Skills detonated by Detonators deal 20% more Damage":
		return "Damage.detonated", modifier.More, 20
	case "Gain 5% of Damage as Extra Chaos Damage":
		return "GainChaos", modifier.Base, 5
	case "Freeze you inflict with Hazards can be Consumed an additional time":
		return "ExtraFreezeUses", modifier.Base, 1
	case "Recover 1% of maximum Life on Kill":
		return "LifeOnKillPct", modifier.Base, 1
	case "Recover 2% of maximum Life on Kill":
		return "LifeOnKillPct", modifier.Base, 2
	case "Detonator skills have 10% increased Area of Effect":
		return "DetonatorArea", modifier.Increase, 10
	case "3% increased Evasion Rating per 10 Intelligence":
		return "EvasionPerTenInt", modifier.Base, 3
	case "+1 to Maximum Energy Shield per 12 Item Evasion on Equipped Body Armour":
		return "ShieldPerTwelveEvasion", modifier.Base, 1
	case "100% increased Evasion Rating from Equipped Body Armour":
		return "BodyEvasion", modifier.Increase, 100
	case "Traps have 5% Surpassing Chance to Rearm", "Hazards have 5% Surpassing Chance to Rearm":
		return "Rearm", modifier.Base, 5
	case "Hazards have 10% Surpassing Chance to Rearm":
		return "Rearm", modifier.Base, 10
	case "Hazards have 15% Surpassing Chance to Rearm":
		return "Rearm", modifier.Base, 15
	case "Traps Triggered by breaking Stealth grant bonuses to the skills they Trigger based on order Triggered:\n•First Trap: 11% chance for Damage with Hits to be Lucky\n•Second Trap: 33% chance for Damage with Hits to be Lucky\n•Third Trap: 66% chance for Damage with Hits to be Lucky":
		return "StealthLuck", modifier.Base, 1
	case "Traps Triggered by breaking Stealth gain bonuses based on order Triggered:\n•First Trap: +10% Surpassing chance to Rearm\n•Second Trap: +20% Surpassing chance to Rearm\n•Third Trap: +40% Surpassing chance to Rearm":
		return "StealthRearm", modifier.Base, 1
	}
	return "", "", 0
}

func (n *Node) hazards() modifier.List {
	var result modifier.List
	for _, line := range n.Lines {
		if n.Unknown <= 0 {
			break
		}
		stat, kind, value := hazardLine(line)
		if stat != "" {
			result.Add(stat, kind, value, fmt.Sprintf("tree.%d", n.Position))
			n.Unknown--
		}
	}
	return result
}

func (r *Result) hazardDefence(intelligence float64) {
	if r.conditions["inStealth"] {
		r.Modifiers.Add("MovementSpeed", modifier.Increase, r.Modifiers.Resolve("StealthSpeed", nil).Increased, "condition.stealth")
	}
	if r.conditions["stealthBrokenRecently"] {
		r.Modifiers.Add("Evasion", modifier.Increase, r.Modifiers.Resolve("EvasionAfterStealth", nil).Increased, "condition.stealthBroken")
	}
	base := r.Modifiers.Resolve("BodyBaseEvasion", nil).Base
	shield := r.Modifiers.Resolve("ShieldPerTwelveEvasion", nil).Base
	bonus := r.Modifiers.Resolve("BodyEvasion", nil).Increased
	per := r.Modifiers.Resolve("EvasionPerTenInt", nil).Base
	if shield > 0 {
		r.Modifiers.Add("EnergyShield", modifier.Base, math.Floor(base/12)*shield, "defence.body")
	}
	if per > 0 {
		r.Modifiers.Add("Evasion", modifier.Increase, math.Floor(intelligence/10)*per, "defence.intelligence")
	}
	if bonus > 0 {
		r.Modifiers.Add("EvasionFromBody", modifier.Base, base*bonus/100, "defence.body")
	}
}
