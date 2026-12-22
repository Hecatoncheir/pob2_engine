package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Временные усиления задаются для выбранного момента боя. Наличие узла
// не доказывает, что персонаж собрал огни или уже сменил форму.
func skillBuffs(m build.Model, r *calculation.Result, kind string) {
	bloodRageBuff(m, r)
	if bonus := r.Modifiers.Resolve("LeechAttackSpeed", nil).Increased; bonus != 0 {
		if m.Config["leeching"].Value == "true" || m.Config["leechingLife"].Value == "true" {
			r.Modifiers.Add("Speed.attack", modifier.Increase, bonus, "item.leeching")
		} else if m.Config["leeching"].Value == "" && m.Config["leechingLife"].Value == "" {
			missing(r, "leeching", "Для прибавки к скорости атаки укажите, похищает ли персонаж ресурс.")
		}
	}
	if clientmeta.HasTag(primaryGem(m).ID, "Lightning") {
		bonus := r.Modifiers.Resolve("LightningSkillSpeed", nil).Increased
		if bonus != 0 {
			r.Modifiers.Add("Speed.attack", modifier.Increase, bonus, "tree.lightning")
			r.Modifiers.Add("Speed.spell", modifier.Increase, bonus, "tree.lightning")
		}
	}
	if m.Config["unholyMight"].Value == "true" {
		r.Modifiers.Add("GainChaos", modifier.Base, 30, "config.unholyMight")
		assumption(r, "config.unholyMight", "Нечестивая мощь принята активной на всём интервале. Изменение эффекта при потере маны не моделируется.")
	}
	purpleFlames(m, r)
	if kind == "spell" || kind == "projectileSpell" {
		demonForm(m, r)
	}
}

// GrantedEffectStatSetsPerLevel, IntoTheBreachPlayer, remnant_effect_+%.
var remnantEffect = [...]float64{
	0, 3, 5, 8, 10, 13, 16, 18, 21, 23, 26, 29, 31, 34, 36, 39, 42, 44, 47, 50,
	52, 54, 56, 58, 60, 62, 64, 66, 68, 70, 72, 74, 76, 78, 80, 82, 84, 86, 88, 90,
}

func purpleFlames(m build.Model, r *calculation.Result) {
	n := buffCount(m, r, "purpleFlames", 10)
	if n == 0 {
		return
	}
	level := buffCount(m, r, "breachLevel", len(remnantEffect))
	if m.Config["breachLevel"].Value == "" {
		assumption(r, "config.breachLevel", "Не указан уровень умения для огней Чаюлы. Использован первый уровень.")
		level = 1
	}
	actions := clientmeta.Actions("Metadata/Items/Gem/SkillGemAscendancyIntoTheBreach")
	if level == 0 || len(actions) != 1 || len(actions[0].Root.Parts) == 0 {
		return
	}
	base := actions[0].Root.Parts[0].Stats["breach_flame_chaos_addition_%"]
	// Сначала округляется прибавка отдельного огня.
	pct := math.Floor(base*(100+remnantEffect[level-1]+r.Modifiers.Resolve("RemnantEffect", nil).Increased)/100) * float64(n)
	r.Modifiers.Add("GainChaos", modifier.Base, pct, "config.purpleFlames")
	assumption(r, "config.purpleFlames", "Принято постоянное число фиолетовых огней Чаюлы. Для сохранения усиления огни нужно собирать в бою.")
}

func buffCount(m build.Model, r *calculation.Result, key string, limit int) int {
	if m.Config[key].Value == "" {
		return 0
	}
	n, ok := parseNumber(m.Config[key].Value)
	if !ok || math.Trunc(n) != n || n < 0 || n > float64(limit) {
		warn(r, "config."+key, "Недопустимый уровень или число зарядов. Проверьте условия усиления.")
		return 0
	}
	return int(n)
}

// GrantedEffectStatSetsPerLevel, DemonFormPlayer, demon_form_grants_cast_speed_+%.
// Значения клиента 27353744 в порядке уровней 1–40.
var demonCastSpeed = [...]float64{
	12, 13, 13, 14, 15, 15, 16, 17, 17, 18, 19, 20, 20, 21, 22, 22, 23, 24, 24, 25,
	26, 26, 27, 28, 28, 29, 30, 30, 31, 32, 32, 33, 33, 33, 34, 34, 34, 35, 35, 35,
}

func demonForm(m build.Model, r *calculation.Result) {
	if manualDemon(m) {
		return
	}
	level := buffCount(m, r, "demonFormLevel", len(demonCastSpeed))
	if level == 0 {
		return
	}
	actions := clientmeta.Actions("Metadata/Items/Gem/SkillGemAscendancyDemonForm")
	if len(actions) != 1 || len(actions[0].Root.Parts) == 0 {
		return
	}
	limit := 10
	if r.Modifiers.Resolve("UnlimitedDemonflame", nil).Known {
		limit = math.MaxInt
	}
	n := buffCount(m, r, "demonflame", limit)
	pct := actions[0].Root.Parts[0].Stats["demon_form_spell_damage_+%_final_per_stack"]
	r.Modifiers.Add("Speed.spell", modifier.Increase, demonCastSpeed[level-1], "config.demonFormLevel")
	r.Modifiers.Add("Damage.spell", modifier.More, pct*float64(n), "config.demonflame")
	assumption(r, "config.demonFormLevel", "Для чар в Форме демона приняты заданные уровень и число зарядов. Потеря здоровья и выход из формы в ротации не моделируются.")
}

func presenceExposure(m build.Model, r *calculation.Result, t *native.Target) {
	if !r.Modifiers.Resolve("PresenceExposure", nil).Known {
		return
	}
	radius := clientmeta.Hazards().Presence * math.Sqrt(max(0, r.Modifiers.Resolve("PresenceArea", nil).Apply(1, modifier.Exact)))
	r.Stats["PresenceRadius"] = radius
	if configured(m, "presenceDistance", configured(m, "enemyDistance", 0)) > radius {
		return
	}
	base := configured(m, "presenceExposureBase", 30)
	pct := r.Modifiers.Resolve("ExposureEffect", nil).Apply(base, modifier.Exact)
	if m.Config["enemyUnique"].Value == "true" {
		pct *= .5
	} else if m.Config["enemyRare"].Value == "true" {
		pct *= .7
	}
	t.ExposurePct = pct
	for _, k := range []string{"Fire", "Cold", "Lightning"} {
		t.Resist[k] -= pct
	}
	r.Stats["PresenceExposurePct"] = pct
	if m.Config["presenceExposureBase"].Value == "" {
		assumption(r, "target.presenceExposure", "Для восприимчивости в присутствии принят базовый эффект из подсказки клиента (30%). Отдельное значение этого узла не подтверждено.")
	}
}

func manualDemon(m build.Model) bool {
	for i, group := range m.Groups {
		if !included(group, i+1 == m.MainGroup) || len(group.Gems) == 0 {
			continue
		}
		if group.Gems[0].Enabled && group.Gems[0].ID == "Metadata/Items/Gem/SkillGemAscendancyDemonForm" {
			return true
		}
	}
	return false
}
