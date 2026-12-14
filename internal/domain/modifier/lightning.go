package modifier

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
