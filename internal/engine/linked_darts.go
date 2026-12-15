package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const dartID = "Metadata/Items/Gems/SkillGemAscendancyDartTraps"

type dartEvents struct {
	skill                                                            *damageGroup
	preview                                                          *linkedAction
	stats                                                            map[string]float64
	triggers, maimedUntil, maimedSeconds, cullAt, threshold, lifePct float64
}

func (d *dartEvents) prepare(m build.Model, r *calculation.Result) {
	granted := r.Modifiers.Resolve("GrantedDarts", nil).Known && r.Modifiers.Resolve("DartsOnHazard", nil).Known
	if !granted {
		if d.skill != nil {
			missing(r, "hazard.darts", "Дротики требуют пассивного умения восхождения, которое даёт их и запускает при срабатывании помехи.")
			d.skill = nil
		}
		return
	}
	if d.skill == nil {
		d.previewDarts(m, r)
		return
	}
	s := d.skill.damage.Stats
	if s["CullRareUnique"] == 0 {
		return
	}
	thresholds := clientmeta.Hazards().Cull
	if m.Config["enemyRare"].Value == "true" {
		d.threshold = thresholds[2]
	}
	if m.Config["enemyUnique"].Value == "true" {
		d.threshold = thresholds[3]
	}
	d.threshold = effectiveCullThreshold(r, d.threshold, s["CullBonusPct"])
	d.lifePct = configured(m, "enemyLifePct", 100)
	r.Stats["CullThresholdPct"] = d.threshold
	assumption(r, "target.cull", "Добивание проверяется до урона по указанному проценту здоровья цели. Момент возможного добивания показан отдельно, без прибавки к DPS.")
}

// Группа исключена из итога. Проверяем доступность срабатывания, но
// не наносим урон, не накладываем состояния и не тратим ресурсы.
func (d *dartEvents) previewDarts(m build.Model, r *calculation.Result) {
	for _, g := range m.Groups {
		if !g.Enabled || !g.ExcludeFromDPS || len(g.Gems) == 0 || !g.Gems[0].Enabled || g.Gems[0].ID != dartID {
			continue
		}
		root, _, ok := clientmeta.LinkedAttack(dartID)
		cd := root.Cooldown[g.Gems[0].Level]
		if !ok || cd[0] <= 0 || cd[1] <= 0 {
			return
		}
		d.preview = &linkedAction{useStock: useStock{stock: cd[0]}}
		d.stats = map[string]float64{"StoredUses": float64(cd[0]), "Cooldown": float64(cd[1]) / 1000}
		diagnostic(r, "calculated", "hazard.darts", "Дротики исключены из итогового урона. Показано число возможных срабатываний с учётом запаса и перезарядки.")
		return
	}
}

func (d *dartEvents) trigger(f *fight) {
	if d.preview != nil {
		d.preview.refill(f.now, d.stats)
		if d.preview.stock > 0 {
			d.preview.take(f.now, d.stats)
			d.triggers++
		}
	}
	if d.skill == nil || !d.skill.spendUse(f) {
		return
	}
	d.triggers++
	d.skill.uses++
	f.linkedStrike(d.skill, f.hitState(d.skill), 0, 1)
}

func (d *dartEvents) onHit(f *fight) {
	if d.threshold > 0 && d.lifePct > 0 && d.lifePct <= d.threshold && d.cullAt == 0 {
		d.cullAt = f.now
	}
	duration := clientmeta.Hazards().Maim[2]
	end := min(f.seconds, f.now+duration)
	d.maimedSeconds += max(0, end-max(f.now, d.maimedUntil))
	d.maimedUntil = end
}

func (d *dartEvents) report(s map[string]float64, seconds float64) {
	if d.preview != nil {
		s["AvailableDartTriggers"] = d.triggers
	}
	if d.skill == nil {
		return
	}
	s["DartTriggers"] = d.triggers
	s["MaimUptimePct"] = 100 * d.maimedSeconds / seconds
	s["MaimSlowPct"] = clientmeta.Hazards().Maim[0] * d.skill.damage.Stats["MaimScale"]
	if d.cullAt > 0 {
		s["CullAtSeconds"] = d.cullAt
	}
}

func prepareMaim(r *calculation.Result, e native.Encounter, m build.Model) {
	for _, g := range m.Groups {
		if !included(g, false) || g.Gems[0].ID != dartID {
			continue
		}
		_, a, ok := clientmeta.LinkedAttack(dartID)
		if !ok || !a.Parts[0].Has("global_maim_on_hit") {
			return
		}
		scale := 1 + a.Quality["maim_effect_+%"]*float64(g.Gems[0].Quality)/1000/100
		s := r.Stats
		s["MaimScale"] = scale
		tmp := maps.Clone(s)
		tmp["EnemyEvasion"] *= max(0, 1-clientmeta.Hazards().Maim[1]*scale/100)
		s["MaimedHitChance"] = e.AttackChance(tmp, r.Modifiers)
		return
	}
}
