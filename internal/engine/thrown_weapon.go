package engine

import (
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func objectConditions(m build.Model, r *calculation.Result, p clientmeta.Part, g build.Gem, source string) {
	s := r.Stats
	s["ObjectOtherTargets"] = math.Floor(configured(m, "nearbyEnemies", 0))
	s["ObjectTargetDistance"] = configured(m, "objectTargetDistance", 0)
	if p.Has("display_thrown_weapon_is_unusable") {
		s["ObjectLocksHand"] = 1
	}
	if recall := configured(m, "objectRecallSeconds", 0); recall > 0 && recall < s["ObjectDuration"] {
		s["ObjectRecall"] = recall
		s["ObjectDuration"] = recall
	}
	assumption(r, source+".return", "Бросок занимает выбранную руку до возврата оружия. Заданный отзыв завершает размещение перед одновременным контактом. Уже выпущенные снаряды завершают полёт. Новое размещение ждёт перезарядки.")
	if g.ID == brinerotID && s["ObjectOtherTargets"] > 0 {
		assumption(r, source+".spread", "Снаряды и цепи выбирают разных врагов с защитой основной цели. Урон остальным врагам показан отдельно, без повторного попадания по основной цели.")
	}
}

func (f *fight) finishPlacement(g *damageGroup, duration float64) {
	s := g.damage.Stats
	end := f.now + duration
	g.ready = max(g.ready, end)
	if s["ObjectRecall"] > 0 && duration == s["ObjectRecall"] && end <= f.seconds+timeEpsilon {
		f.gems.add("ThrownRecalls", 1)
	}
	if s["ObjectLocksHand"] == 0 {
		return
	}
	f.thrownUntil = end
	f.thrownHand = int(s["ObjectHand"])
	f.gems.add("ThrownWeaponSeconds", max(0, min(f.seconds, end)-f.now))
}

// Связанные с объектом действия разрешены. Обычным атакам правой рукой
// не мешает занятая левая. Умения без оружия и чары не задерживаются.
func (f *fight) needsThrownWeapon(g *damageGroup) bool {
	if f.now+timeEpsilon >= f.thrownUntil || g.automatic || g.minion {
		return false
	}
	s := g.damage.Stats
	if s["ObjectLocksHand"] > 0 {
		return true
	}
	if !clientmeta.HasTag(g.id, "Attack") {
		return false
	}
	if f.thrownHand == 2 && s["ObjectDual"] == 0 {
		return false
	}
	return s["WeaponSpeed"] > 0 || s["WeaponPhysicalMax"] > 0
}

// Для удара обеими руками считаем конверсию и критический шанс каждой
// отдельно. Штраф за два оружия применяется один раз при запуске действия.
func thrownDamage(base native.SkillDamage, a clientmeta.Action, level int) native.SkillDamage {
	d := partDamage(base, a, level)
	p := a.Parts[0]
	if n := p.Value(level, "number_of_chains"); n > 0 {
		d.Stats["ObjectChains"] = n
		d.Stats["ObjectProjectiles"] = max(1, p.Value(level, "base_number_of_projectiles"))
		d.Stats["ObjectOtherTargets"] = base.Stats["ObjectOtherTargets"]
	}
	if base.Stats["ObjectDual"] == 0 || !p.Has("display_skill_hits_with_both_weapons_when_dual_wielding") {
		return d
	}
	other := base
	other.Stats = maps.Clone(base.Stats)
	other.Stats["WeaponPhysicalMin"], other.Stats["WeaponPhysicalMax"] = base.Stats["ObjectSecondMin"], base.Stats["ObjectSecondMax"]
	other.Mods = slices.Clone(base.Mods)
	other.Mods.Add("CritChance", modifier.Base, base.Stats["ObjectCritDelta"], a.ID)
	off := partDamage(other, a, level)
	for _, element := range damageElements {
		d.Stats[element+"Average"] += off.Stats[element+"Average"]
	}
	d.Stats["AverageDamage"] += off.Stats["AverageDamage"]
	d.Stats["HitDPS"] += off.Stats["HitDPS"]
	return d
}

func (g *damageGroup) objectInRange(id string, distance float64) bool {
	if id == tempestCopy {
		return distance <= g.damage.Stats["MutewindCopyRange"]+timeEpsilon
	}
	a := g.payload.actions[id]
	if len(a.Parts) == 0 {
		return true
	}
	radius := a.Parts[0].Value(g.rite.level, "active_skill_base_area_of_effect_radius") / 10
	scale := math.Sqrt(max(0, g.damage.Mods.Resolve("SkillArea", nil).Apply(1, modifier.Exact)))
	return radius <= 0 || distance <= radius*scale+timeEpsilon
}

func (g *damageGroup) reportConduit(s map[string]float64, hits float64) {
	stats := g.damage.Stats
	others := stats["ObjectOtherTargets"]
	if others <= 0 || stats["ObjectChains"] <= 0 || g.strikes <= 0 {
		return
	}
	missiles := stats["ObjectProjectiles"]
	direct := min(others, missiles-1)
	chains := min(others-direct, missiles*stats["ObjectChains"])
	s["ConduitOtherDirectHits"] += direct * g.strikes
	s["ConduitChainHits"] += chains * g.strikes
	s["ConduitOtherHitDPS"] += (direct + chains) * hits
}
