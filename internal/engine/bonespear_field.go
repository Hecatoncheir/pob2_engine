package engine

import (
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const bonespearHazard = "BonespearFieldHazardPlayer"

func (c *Calculator) bonespearAttack(m build.Model, r *calculation.Result, source string, g build.Gem, a clientmeta.Attack, main, off equipment) string {
	item, err := findItem(m, m.Slots["Boots"])
	if err != nil || !c.parseItem(item.Raw).isNamedUnique("Metadata/Items/Armours/Boots/FourBootsStr3", "The Infinite Pursuit", "Бесконечная погоня") {
		diagnostic(r, "missing", source, "Это умение даруют уникальные поножи «Бесконечная погоня».")
		return ""
	}
	if r.Modifiers.Resolve("RequiresBow", nil).Known && !main.matchesWeapon("bow") {
		reportAttackWeapon(r, source, "bow", main, off)
		return ""
	}
	w, origin := bonespearWeapon(m, r, g.Level, source, main, off)
	if w.Speed <= 0 {
		return ""
	}
	p := clientmeta.Actions(g.ID)[0].Root.Parts[1]
	r.Modifiers.Add("SupportImpales", modifier.Base, p.Value(g.Level, "inflict_impale_X_times_on_hit"), source)
	r.Modifiers.Add("ImpaleMagnitude", modifier.More, p.Value(g.Level, "active_skill_impale_magnitude_+%_final"), source)
	r.Stats["WeaponPhysicalMin"], r.Stats["WeaponPhysicalMax"], r.Stats["WeaponSpeed"] = w.Min, w.Max, w.Speed
	attackHit(r, w, source, origin, g, a)
	return "physical"
}

func bonespearWeapon(m build.Model, r *calculation.Result, level int, source string, main, off equipment) (weaponStats, string) {
	if martialAttackWeapon(main) {
		if martialAttackWeapon(off) {
			warn(r, source, "Для поля с двумя воинскими оружиями используется только основная рука.")
			basicLocalDamage(r, false)
		}
		return *main.weapon, "weapon." + main.definition.ID
	}
	if main.name == "" && martialAttackWeapon(off) {
		basicLocalDamage(r, true)
		return *off.weapon, "weapon." + off.definition.ID
	}
	if basicLoadouts["unarmed"].matches(main, off) && !bonespearCaster(off) {
		if w, ok := unarmedBase(m, r, level); ok {
			return w, "character.unarmed"
		}
	}
	warn(r, source, "Для поля требуется воинское оружие или комплект для атаки без оружия.")
	return weaponStats{}, ""
}

func martialAttackWeapon(w equipment) bool {
	return martialWeapon(w) || w.matchesWeapon("talisman") || basicWeapon(w, "/Traps/")
}

func bonespearCaster(w equipment) bool {
	id := w.definition.ID
	return strings.Contains(id, "/Wands/") || strings.Contains(id, "/Staves/")
}
