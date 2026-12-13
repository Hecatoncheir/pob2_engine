package modifier

// Численные свойства дерева, экипировки и пользовательских модификаторов.
// Для шанса и силы состояний используются разные показатели.
func addAilments(rules map[string]bonusRule) {
	for text, stat := range map[string]string{
		"flammability magnitude": "IgniteChance", "chance to shock": "ShockChance",
		"magnitude of shock you inflict": "ShockMagnitude", "shock duration": "ShockDuration",
		"magnitude of poison you inflict": "PoisonMagnitude", "poison duration": "PoisonDuration",
		"magnitude of bleeding you inflict": "BleedMagnitude", "bleeding duration": "BleedDuration",
		"ignite magnitude": "IgniteMagnitude", "ignite duration on enemies": "IgniteDuration",
		"magnitude of damaging ailments you inflict":     "DamagingMagnitude",
		"duration of damaging ailments on enemies":       "DamagingDuration",
		"magnitude of non-damaging ailments you inflict": "ShockMagnitude",
	} {
		rules["#% increased "+text] = bonusRule{stat, Increase, 1}
		rules["#% reduced "+text] = bonusRule{stat, Increase, -1}
	}
	for text, stat := range map[string]string{
		"damage penetrates #% lightning resistance":           "Penetration.lightning",
		"damage penetrates #% fire resistance":                "Penetration.fire",
		"damage penetrates #% cold resistance":                "Penetration.cold",
		"damage penetrates #% of enemy elemental resistances": "Penetration.elemental",
		"damage penetrates #% elemental resistances":          "Penetration.elemental",
		"#% chance to poison on hit":                          "PoisonChance", "#% chance to inflict bleeding on hit": "BleedChance",
		"#% chance to cause bleeding on hit": "BleedChance", "#% chance to bleed on hit": "BleedChance",
		"#% шанс отравить при нанесении удара":             "PoisonChance",
		"#% шанс вызвать кровотечение при нанесении удара": "BleedChance",
	} {
		rules[text] = bonusRule{stat, Base, 1}
	}
	rules["ignites you inflict deal damage #% faster"] = bonusRule{"IgniteFaster", Increase, 1}
	rules["bleeding you inflict deals damage #% faster"] = bonusRule{"BleedFaster", Increase, 1}
	rules["poisons you inflict deal damage #% faster"] = bonusRule{"PoisonFaster", Increase, 1}
	rules["damaging ailments deal damage #% faster"] = bonusRule{"BleedFaster PoisonFaster IgniteFaster", Increase, 1}
	rules["#% more ignite duration"] = bonusRule{"IgniteDuration", More, 1}
	rules["#% less poison duration"] = bonusRule{"PoisonDuration", More, -1}
	rules["#% less magnitude of shock you inflict"] = bonusRule{"ShockMagnitude", More, -1}
}
