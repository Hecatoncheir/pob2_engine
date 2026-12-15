package native

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Явное условие отличается от неизвестного. Например, бонус за отсутствие
// недавних попаданий не действует, пока пользователь не задаст состояние.
type Conditions map[string]bool

var conditionalSuffixes = []struct{ suffix, key string }{
	{" if you've gained a power charge recently", "powerGainedRecently"},
	{" if you've used a life flask in the past 8 seconds", "lifeFlaskUsed"},
	{" if you've used a flask in the past 8 seconds", "flaskUsed"},
	{" if you have consumed a corpse recently", "corpseConsumedRecently"},
	{" if you have shapeshifted to human form recently", "humanRecently"},
	{" if you've ignited an enemy recently", "ignitedRecently"},
	{" while wielding a martial weapon", "martialWeapon"},
	{" while dual wielding", "dualWielding"},
	{" against maimed enemies", "enemyMaimed"},
	{" against stunned enemies", "enemyStunned"},
	{" against heavy stunned enemies", "enemyHeavyStunned"},
	{" against enemies that have exited your presence recently", "leftPresence"},
	{" against poisoned enemies", "enemyPoisoned"},
	{" against frozen targets", "enemyFrozen"},
	{" when on low life", "lowLife"},
	{" if you've chilled an enemy recently", "chilledRecently"},
	{" against enemies affected by blood boils", "enemyBloodBoils"},
	{" against rare or unique enemies", "rareOrUnique"},
	{" against enemies with an open weakness", "openWeakness"},
	{" against undead enemies", "enemyUndead"},
	{" against hindered enemies", "enemyHindered"},
	{" while parrying", "parrying"},
	{" if stealth has broken recently", "stealthBrokenRecently"},
	{" while in stealth", "inStealth"},
	{" against burning enemies", "enemyBurning"},
	{" against enemies that are on low life", "enemyLowLife"},
	{" against targets that are on low life", "enemyLowLife"},
	{" against enemies affected by elemental ailments", "enemyElementalAilment"},
	{" against enemies affected by ailments", "enemyAiling"},
	{" against high alert enemies", "enemyHighAlert"},
	{" against immobilised enemies", "enemyImmobilised"},
	{" against unique enemies", "enemyUnique"},
	{" if your hits have extracted impale in the past 8 seconds", "impaleLastEight"},
	{" if you've inflicted a damaging ailment in the past 8 seconds", "damagingAilmentLastEight"},
	{" if you've used a mana flask in the past 8 seconds", "manaFlaskUsed"},
	{" if you've consumed a power charge recently", "powerSpentRecently"},
	{" if you've consumed a frenzy charge in the past 8 seconds", "frenzySpent"},
	{" if you've been stunned recently", "stunnedRecently"},
	{" if you've killed recently", "killedRecently"},
	{" if a minion has been killed recently", "minionDiedRecently"},
	{" while you have an ally in your presence", "allyNearby"},
	{" when on full life", "!notFullLife"},
	{" while moving", "moving"},
	{" if you've blocked a hit with a blocking skill recently", "blockedRecently"},
	{" if you've\nused a mana flask in the past 8 seconds", "manaFlaskUsed"},
	{" while ignited", "ignited"},
	{" if you've consumed an endurance charge in the past 8 seconds", "enduranceSpent"},
	{" if energy shield recharge has started in the past 2 seconds", "shieldRechargeStarted"},
	{" if you've dodge rolled recently", "rolledRecently"},
	{" when not on full life", "notFullLife"},
	{" against enemies with fully broken armour", "enemyBrokenArmour"},
	{" while sprinting", "sprinting"},
	{" while surrounded", "surrounded"},
	{" while leeching", "leeching"},
	{" while channelling", "channelling"},
	{" while shapeshifted", "shapeshifted"},
	{" while your companion is in your presence", "companionNearby"},
	{" while you have a totem", "hasTotem"},
	{" while you have energy shield", "hasEnergyShield"},
	{" while on full energy shield", "fullEnergyShield"},
	{" if you have been hit recently", "hitRecently"},
	{" if you haven't been hit recently", "!hitRecently"},
	{" if you have hit an enemy recently", "hitEnemyRecently"},
	{" against bleeding enemies", "enemyBleeding"},
	{" against blinded enemies", "enemyBlinded"},
	{" against pinned enemies", "enemyPinned"},
	{" with daggers", "dagger"},
	{" if you've been hit recently", "hitRecently"},
	{" if you haven't dealt a critical hit recently", "!critRecently"},
	{" if you've dealt a critical hit in the past 8 seconds", "critLastEight"},
	{" against rare and unique enemies", "rareOrUnique"},
	{" with crossbows", "crossbow"},
	{" with bows", "bow"},
	{" with quarterstaves", "quarterstaff"},
	{" with one handed melee weapons", "oneHandedMelee"},
	{" with two handed melee weapons", "twoHandedMelee"},
	{" with melee weapons", "meleeWeapon"},
	{" with one handed weapons", "oneHanded"},
	{" with two handed weapons", "twoHanded"},
}

func (c Conditions) Expand() {
	if c["sprinting"] {
		c["moving"] = true
	}
	if c["fullEnergyShield"] {
		c["hasEnergyShield"] = true
	}
}

func (c Conditions) active(key string) bool {
	k, negative := strings.CutPrefix(key, "!")
	v, known := c[k]
	return known && v != negative
}

// Только безусловный текст до одного из известных окончаний.
// Неизвестный остаток не превращается в постоянное свойство.
var conditionalStats = map[string]string{
	"mana cost efficiency of attacks":    "AttackCostEfficiency",
	"chance to inflict ailments":         "AilmentChance",
	"minions deal damage":                "MinionDamage",
	"duration of chill inflicted on you": "IncomingChillDuration",
	"stun threshold":                     "StunThreshold", "skill speed": "Speed", "area of effect": "SkillArea",

	"critical damage bonus": "CritBonus",
	"critical hit chance":   "CritChance",
	"block chance":          "BlockChance", "chance to block": "BlockChance",
	"armour": "Armour", "evasion rating": "Evasion", "accuracy rating": "Accuracy",
	"armour and evasion rating":         "Armour Evasion",
	"armour, evasion and energy shield": "Armour Evasion EnergyShield",
	"deflection rating":                 "Deflection", "maximum energy shield": "EnergyShield",
	"energy shield recharge rate": "EnergyShieldRechargeRate",
	"life regeneration rate":      "LifeRegenRate", "mana regeneration rate": "ManaRegenRate",
	"movement speed": "MovementSpeed", "attack speed": "Speed.attack", "cast speed": "Speed.spell",
	"damage": "Damage", "spell damage": "Damage.spell", "elemental damage": "Damage.elemental",
	"physical damage": "Damage.physical", "fire damage": "Damage.fire", "attack damage": "Damage.attack",
	"damage with hits": "Damage.hit", "melee damage": "Damage.melee",
}

var conditionalNumber = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)% (increased|reduced) (.+)$`)

func conditionalBonus(line, source string) modifier.List {
	p := conditionalNumber.FindStringSubmatch(line)
	if p == nil {
		if mods := conditionalResistance(line, source); len(mods) > 0 {
			return mods
		}
		if mods := modifier.Additional(line, source); len(mods) > 0 {
			return mods
		}
		return protectionLine(line, source)
	}
	value, _ := strconv.ParseFloat(p[1], 64)
	if p[2] == "reduced" {
		value = -value
	}
	var mods modifier.List
	for _, stat := range strings.Fields(conditionalStats[p[3]]) {
		mods.Add(stat, modifier.Increase, value, source)
	}
	return mods
}

func (c Conditions) parse(line, source string) (modifier.List, bool) {
	line = strings.ToLower(line)
	if _, ok := fixedProtection[line]; ok {
		return protectionLine(line, source), true
	}
	for _, rule := range conditionalSuffixes {
		first, found := strings.CutSuffix(line, rule.suffix)
		if !found {
			continue
		}
		if strings.HasPrefix(rule.suffix, " with ") {
			first = strings.Replace(first, " increased damage", " increased attack damage", 1)
		}
		return c.match(rule.key, first, source)
	}
	mods := protectionLine(line, source)
	return mods, len(mods) > 0
}

func (c Conditions) match(key, line, source string) (modifier.List, bool) {
	if c == nil {
		return nil, false
	}
	if k, negative := strings.CutPrefix(key, "!"); negative {
		if _, known := c[k]; !known {
			return nil, false
		}
	}
	mods := conditionalBonus(line, source)
	if len(mods) == 0 {
		return nil, false
	}
	if !c.active(key) {
		return nil, true
	}
	return mods, true
}

// В отчёте различаем неизвестное условие и явно выключенный эффект.
func (n *Node) needsCondition(line, source string, c Conditions) bool {
	if _, ok := fixedProtection[strings.ToLower(line)]; ok {
		return false
	}
	if c == nil {
		return false
	}
	for _, rule := range conditionalSuffixes {
		if !strings.HasSuffix(strings.ToLower(line), rule.suffix) {
			continue
		}
		key := strings.TrimPrefix(rule.key, "!")
		if _, known := c[key]; known || strings.HasPrefix(rule.suffix, " with ") {
			return false
		}
		if _, ok := (Conditions{key: true}).parse(line, source); !ok {
			return false
		}
		n.Missing = append(n.Missing, key)
		return true
	}
	return false
}

func (n *Node) conditionalProperty(line, source string, c Conditions) (modifier.List, bool) {
	mods, key := modifier.Property(line, source)
	if key == "" || c == nil {
		return nil, false
	}
	k := strings.TrimPrefix(key, "!")
	if _, known := c[k]; !known {
		n.Missing = append(n.Missing, k)
	}
	if !c.active(key) {
		return nil, true
	}
	return mods, true
}

func (n *Node) protectionProperty(line, source string, c Conditions) (modifier.List, bool) {
	if mods, ok := n.conditionalProperty(line, source, c); ok {
		return mods, true
	}
	if n.needsCondition(line, source, c) {
		return nil, true
	}
	return c.parse(line, source)
}

func (n *Node) protection(c Conditions) modifier.List {
	if n.Unknown == 0 {
		return nil
	}
	var result modifier.List
	source := fmt.Sprintf("tree.%d", n.Position)
	for _, line := range n.Lines {
		if c["linkedHazard"] && strings.HasSuffix(line, "if you've Chilled an Enemy Recently") {
			continue
		}
		mods, ok := n.protectionProperty(line, source, c)
		if !ok {
			continue
		}
		result = append(result, mods...)
		n.Unknown--
		if n.Unknown == 0 {
			break
		}
	}
	return result
}

var conditionalResists = map[string]string{
	"% to fire resistance": "FireResist", "% to cold resistance": "ColdResist",
	"% to lightning resistance": "LightningResist", "% to chaos resistance": "ChaosResist",
	"% to maximum elemental resistances": "FireResistMax ColdResistMax LightningResistMax",
	"% to maximum fire resistance":       "FireResistMax", "% to maximum cold resistance": "ColdResistMax",
	"% to maximum lightning resistance": "LightningResistMax",
}

func conditionalResistance(line, source string) modifier.List {
	if !strings.HasPrefix(line, "+") {
		return nil
	}
	pos := strings.IndexByte(line, '%')
	if pos < 2 {
		return nil
	}
	n, err := strconv.ParseFloat(line[1:pos], 64)
	if err != nil {
		return nil
	}
	var result modifier.List
	for _, stat := range strings.Fields(conditionalResists[line[pos:]]) {
		result.Add(stat, modifier.Base, n, source)
	}
	return result
}
