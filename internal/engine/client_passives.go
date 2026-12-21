package engine

import (
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Свойства основного умения пересчитываются отдельно для каждой группы.
func clientConditions(m build.Model, r *calculation.Result, e native.Encounter) {
	flags := e.Conditions
	skill := primaryGem(m)
	for _, tag := range []string{"Cold", "Fire", "Attack", "Spell", "Plant", "Mark", "Offering", "Channel", "Grenade", "Detonator", "Herald", "Slam", "Chaos", "Melee", "Projectile", "Lightning", "Hazard", "Fragment", "Storm", "Bone", "Warcry", "Strike", "Area", "Companion", "SummonsTotem", "TotemsAreBallistae", "Orb", "CreatesSandDisk", "IceCrystal", "Invocation", "CreatesMinion", "Bow"} {
		flags[strings.ToLower(tag)+"Skill"] = clientmeta.HasTag(skill.ID, tag)
	}
	flags["shapeshiftSkill"] = clientmeta.HasTag(skill.ID, "Shapeshift")
	flags["crossbowSkill"] = clientmeta.HasTag(skill.ID, "CrossbowSkill")
	flags["totemSkill"] = flags["summonstotemSkill"]
	flags["ballistaSkill"] = flags["totemsareballistaeSkill"]
	flags["companionSkill"] = flags["companionSkill"] || clientmeta.HasTag(skill.ID, "CreatesCompanion")
	if m.Config["nearTotems"].Value != "" {
		r.Modifiers.Add("NearbyTotems", modifier.Base, configured(m, "nearTotems", 0), "config.nearTotems")
	}
	flags["fissureSkill"] = clientmeta.HasTag(skill.ID, "CreatesFissure")
	flags["commandSkill"] = clientmeta.HasTag(skill.ID, "CommandsMinions")
	flags["shieldSkill"] = clientmeta.HasTag(skill.ID, "ShieldSkill")
	flags["beyondSixMetres"] = e.Distance > 6
	for _, weapon := range []string{"quarterstaff", "axe", "mace", "spear", "dagger", "twoHandedMelee", "flail", "sword", "bow"} {
		if _, ok := flags[weapon]; !ok {
			flags[weapon] = false
		}
	}
	armour := r.Modifiers.Resolve("HelmetItemArmour", nil).Base
	evade := r.Modifiers.Resolve("HelmetItemEvasion", nil).Base
	flags["helmetArmourHigher"] = armour > evade
	flags["helmetEvasionHigher"] = evade > armour
	counts := supportCounts(m)
	for _, colour := range []string{"Red", "Green", "Blue"} {
		flags["five"+colour] = counts[colour] >= 5
		flags["ten"+colour] = counts[colour] >= 10
	}
	flags["majorityRed"] = counts["Red"] > max(counts["Green"], counts["Blue"])
	flags["majorityGreen"] = counts["Green"] > max(counts["Red"], counts["Blue"])
	flags["majorityBlue"] = counts["Blue"] > max(counts["Green"], counts["Red"])
	heraldConditions(m, flags)
}

func heraldConditions(m build.Model, flags native.Conditions) {
	for _, key := range []string{"activeHerald", "heraldAsh", "heraldIce", "heraldThunder", "heraldBlood", "heraldPlague"} {
		flags[key] = false
	}
	for _, g := range m.Groups {
		if !g.Enabled || len(g.Gems) == 0 || !g.Gems[0].Enabled {
			continue
		}
		id := g.Gems[0].ID
		// Вспомогательные группы дают отдельные события, но не теги основного удара.
		for _, tag := range []string{"Fragment", "TotemsAreBallistae", "Warcry", "Hazard", "Offering"} {
			if clientmeta.HasTag(id, tag) {
				flags["has"+tag+"Source"] = true
			}
		}
		if !clientmeta.HasTag(id, "Herald") {
			continue
		}
		flags["activeHerald"] = true
		if _, name, ok := strings.Cut(id, "HeraldOf"); ok {
			flags["herald"+name] = true
		}
	}
}
