package native

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Все многосоставные эффекты проверяем по полному тексту экспорта.
var fixedProtection = map[string][]struct {
	stat, kind string
	value      float64
}{
	"skills gain a base life cost equal to base mana cost":                   {{"AdditionalLifeCost", modifier.Base, 1}},
	"cannot be critically hit":                                               {{"CannotTakeCritical", modifier.Base, 1}},
	"maximum life is 1\nimmune to chaos damage and bleeding":                 {{"ChaosImmune", modifier.Base, 1}, {"BleedImmune", modifier.Base, 1}},
	"all damage is taken from mana before life\n50% less mana recovery rate": {{"ManaBeforeLife", modifier.Base, 100}, {"ManaRegenRate", modifier.More, -50}},
	"accuracy rating is doubled\nnever deal critical hits":                   {{"Accuracy", modifier.More, 100}, {"CannotCrit", modifier.Base, 1}},
	"gain accuracy rating equal to your intelligence":                        {{"AccuracyFromInt", modifier.Base, 100}},
	"grants skill: <underline>{virtuous barrier}":                            {{"VirtuousBarrier", modifier.Base, 1}},
	"inherent bonuses gained from attributes are doubled":                    {{"InherentBonus", modifier.More, 100}},
	"chance to evade is unlucky\nchance to deflect is lucky":                 {{"UnluckyEvade", modifier.Base, 1}, {"LuckyDeflect", modifier.Base, 1}},
	"enemies have an accuracy penalty against you based on distance":         {{"EnemyDistancePenalty", modifier.Base, 1}},
}

var protectionNumber = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)

var protectionRules = map[string]struct {
	stats, kind string
	sign        float64
}{
	"+# to all attributes":                    {"Str Dex Int", modifier.Base, 1},
	"#% less attributes":                      {"Str Dex Int", modifier.More, -1},
	"#% increased chance to inflict ailments": {"AilmentChance", modifier.Increase, 1},
	"gain # life per enemy killed":            {"LifeGainKill", modifier.Base, 1},
	"recover #% of maximum mana on kill":      {"ManaGainKillPct", modifier.Base, 1},
	"#% increased block chance":               {"BlockChance", modifier.Increase, 1},
	"+#% to block chance":                     {"BlockChance", modifier.Base, 1},
	"+#% to maximum block chance":             {"BlockLimit", modifier.Base, 1},
	"maximum block chance is #%":              {"BlockLimitOverride", modifier.Base, 1},
	"you take #% of damage from blocked hits": {"BlockedDamage", modifier.Base, 1},
	"gain #% base chance to block from equipped shield instead of the shield's value": {"ShieldBlockOverride", modifier.Base, 1},
	"recover # life when you block":                         {"LifeOnBlock", modifier.Base, 1},
	"# life gained when you block":                          {"LifeOnBlock", modifier.Base, 1},
	"# mana gained when you block":                          {"ManaOnBlock", modifier.Base, 1},
	"gain # energy shield when you block":                   {"EnergyShieldOnBlock", modifier.Base, 1},
	"#% of damage taken bypasses energy shield":             {"ShieldBypass", modifier.Base, 1},
	"#% of damage is taken from mana before life":           {"ManaBeforeLife", modifier.Base, 1},
	"#% of elemental damage is taken from mana before life": {"ManaBeforeLife.elemental", modifier.Base, 1},
	"#% less elemental damage taken":                        {"DamageTaken.elemental", modifier.More, -1},
	"#% of physical damage taken as fire damage":            {"PhysicalAsFire", modifier.Base, 1},
	"#% of physical damage taken as cold damage":            {"PhysicalAsCold", modifier.Base, 1},
	"#% of physical damage taken as lightning damage":       {"PhysicalAsLightning", modifier.Base, 1},
	"#% of physical damage taken as chaos damage":           {"PhysicalAsChaos", modifier.Base, 1},
	"#% of lightning damage taken as fire damage":           {"LightningAsFire", modifier.Base, 1},
	"#% of cold damage taken as fire damage":                {"ColdAsFire", modifier.Base, 1},
	"gain deflection rating equal to #% of evasion rating":  {"DeflectionFromEvasion", modifier.Base, 1},
	"gain deflection rating equal to #% of armour":          {"DeflectionFromArmour", modifier.Base, 1},
	"gain #% of evasion rating as extra armour":             {"ArmourFromEvasion", modifier.Base, 1},
	"#% increased deflection rating":                        {"Deflection", modifier.Increase, 1},
	"prevent +#% of damage from deflected hits":             {"DeflectedPrevention", modifier.Base, 1},
	"#% reduced penalty to accuracy rating at range":        {"RangePenalty", modifier.Increase, -1},
	"#% increased penalty to accuracy rating at range":      {"RangePenalty", modifier.Increase, 1},
	"maximum chance to evade is #%":                         {"EvadeCap", modifier.Base, 1},
	"maximum physical damage reduction is #%":               {"PhysicalCap", modifier.Base, 1},
	"defend with #% of armour":                              {"DefendArmourPct", modifier.Base, 1},
	"#% reduced armour, evasion and energy shield":          {"Armour Evasion EnergyShield", modifier.Increase, -1},
	"#% reduced maximum energy shield":                      {"EnergyShield", modifier.Increase, -1},
	"+#% of armour also applies to elemental damage":        {"ElementalArmour", modifier.Base, 1},
	"#% of armour also applies to elemental damage":         {"ElementalArmour", modifier.Base, 1},
	"+#% of armour also applies to fire damage":             {"FireArmour", modifier.Base, 1},
	"+#% of armour also applies to cold damage":             {"ColdArmour", modifier.Base, 1},
	"+#% of armour also applies to lightning damage":        {"LightningArmour", modifier.Base, 1},
}

func protectionLine(line, source string) modifier.List {
	var mods modifier.List
	for _, m := range fixedProtection[line] {
		mods.Add(m.stat, m.kind, m.value, source)
	}
	if len(mods) > 0 {
		return mods
	}
	pos := protectionNumber.FindStringIndex(line)
	if pos == nil {
		return mods
	}
	key := line[:pos[0]] + "#" + line[pos[1]:]
	rule, ok := protectionRules[key]
	if !ok {
		return nil
	}
	value, _ := strconv.ParseFloat(line[pos[0]:pos[1]], 64)
	for _, stat := range strings.Fields(rule.stats) {
		mods.Add(stat, rule.kind, rule.sign*value, source)
	}
	return mods
}
