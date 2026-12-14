package modifier

// Имена эффектов общие для предметов, дерева и пользовательских строк.
func addLightning(rules map[string]bonusRule) {
	rules["has # charm slots"] = bonusRule{"CharmSlots", Base, 1}
	rules["#% reduced effect of shock on you"] = bonusRule{"ShockReceived", Increase, -1}
	rules["add #% of maximum energy shield to your stun threshold"] = bonusRule{"ShieldToStun", Base, 1}
	rules["add #% of maximum energy shield to your ailment threshold"] = bonusRule{"ShieldToAilment", Base, 1}
	for text, stat := range map[string]string{
		"+# to level of all lightning spell skills":                                         "LightningSpellLevel",
		"+# к уровню всех чар молнии":                                                       "LightningSpellLevel",
		"gain #% of damage as extra lightning damage":                                       "ExtraLightning",
		"gain #% of lightning damage as extra cold damage":                                  "LightningAsCold",
		"grants skill: level # lightning bolt":                                              "GrantedLightningBolt",
		"+# to limit for elemental skills":                                                  "ElementalLimit",
		"remnants you create reappear once, # seconds after being collected":                "RemnantEcho",
		"remnants can be collected from #% further away":                                    "RemnantRange",
		"#% chance to create an additional remnant":                                         "AdditionalRemnant",
		"#% chance for remnants you create to grant their effects twice":                    "DoubleRemnant",
		"+# to maximum lightning infusions":                                                 "LightningInfusionLimit",
		"regenerate #% of maximum mana per second if you have collected a remnant recently": "RecentRemnantMana",
		"regenerate #% of maximum life per second if you have collected a remnant recently": "RecentRemnantLife",
	} {
		rules[text] = bonusRule{stat, Base, 1}
	}
	for text, stat := range map[string]string{
		"stun threshold":                                                   "StunThreshold",
		"energy shield from equipped helmet":                               "HelmetShield",
		"energy shield from equipped focus":                                "FocusShield",
		"light radius":                                                     "LightRadius",
		"mana cost efficiency":                                             "ManaCostEfficiency",
		"elemental infusion duration":                                      "InfusionDuration",
		"spell damage per 100 maximum mana":                                "SpellPerMana",
		"spell damage if you've dealt a critical hit recently":             "RecentCritSpell",
		"cast speed if you've dealt a critical hit recently":               "RecentCritCast",
		"spell damage if you have consumed an elemental infusion recently": "RecentInfusionSpell",
		"elemental damage if you've shocked an enemy recently":             "RecentShockElemental",
		"mana regeneration rate if you have shocked an enemy recently":     "RecentShockMana",
	} {
		rules["#% increased "+text] = bonusRule{stat, Increase, 1}
	}
}

var lightningFlags = map[string]string{
	"lightning damage from hits contributes to electrocution buildup": "LightningElectrocution",
	"you have arcane surge":                                   "ArcaneSurge",
	"grants skill: <underline>{elemental storm}":              "GrantedElementalStorm",
	"trigger elemental storm on critical hit with spells":     "StormOnCrit",
	"critical hits ignore enemy monster lightning resistance": "CritIgnoreLightning",
	"trigger lightning bolt skill on critical hit":            "BoltOnCrit",
}

func lightningFlag(line, source string) List {
	stat := lightningFlags[line]
	if stat == "" {
		return nil
	}
	var result List
	result.Add(stat, Base, 1, source)
	if stat == "ArcaneSurge" {
		result.Add("Speed.spell", Increase, 15, source)
		result.Add("ManaRegenRate", More, 20, source)
	}
	return result
}
