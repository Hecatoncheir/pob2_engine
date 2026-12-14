package modifier

func addRecovery(rules map[string]bonusRule) {
	for tag, name := range map[string]string{"Life": "life", "Mana": "mana"} {
		amount, speed := tag+"LeechAmount", tag+"LeechSpeed"
		rules["#% increased amount of "+name+" leeched"] = bonusRule{amount, Increase, 1}
		rules["leech "+name+" #% faster"] = bonusRule{speed, Increase, 1}
		rules["leech "+name+" #% slower"] = bonusRule{speed, Increase, -1}
		rules["#% of spell damage leeched as "+name] = bonusRule{"Spell" + tag + "Leech", Base, 1}
		rules["#% of damage leeched as "+name] = bonusRule{tag + "Leech", Base, 1}
		for _, text := range []string{"#% of physical attack damage leeched as ", "leeches #% of physical damage as ", "leeches #% of physical attack damage as ", "leech #% of physical attack damage as "} {
			rules[text+name] = bonusRule{"Physical" + tag + "Leech", Base, 1}
		}
	}
	for tag, name := range map[string]string{"Power": "power", "Frenzy": "frenzy", "Endurance": "endurance"} {
		rules["+# to maximum "+name+" charges"] = bonusRule{"Max" + tag + "Charges", Base, 1}
		rules["#% increased "+name+" charge duration"] = bonusRule{tag + "ChargeDuration", Increase, 1}
	}
	rules["#% increased endurance, frenzy and power charge duration"] = bonusRule{"EnduranceChargeDuration FrenzyChargeDuration PowerChargeDuration", Increase, 1}
}
