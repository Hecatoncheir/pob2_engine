package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	rendingDash       = "RendingDashPlayer"
	uniqueRendingDash = "UniqueRendingDashPlayer"
)

type dashState struct {
	landed remainder
	blades int
}

func hasDash(m build.Model) bool {
	for _, g := range m.Groups {
		if !included(g, false) {
			continue
		}
		switch g.Gems[0].ID {
		case "Metadata/Items/Gems/SkillGemRendingDash", "Metadata/Items/Gems/UniqueSkillGemRendingDash":
			return true
		}
	}
	return false
}

func rendingDashStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	if p.Has("cannot_cause_bleeding") {
		r.Modifiers.Add("CannotBleed", modifier.Base, 1, source)
	}
	s := r.Stats
	s["RendingDashHits"] = 1
	s["RendingDashRangeMetres"] = p.Value(g.Level, "base_melee_dash_range") / 10
	s["RendingDashWindMorePct"] = p.Value(g.Level, "active_skill_consume_wind_blade_with_magnitude_+%_final_on_hit")
	s["RendingDashWindsPerUse"] = p.Value(g.Level, "gain_cooldown_charge_after_activating_x_wind_blades")
	s["RendingDashBloodToLifeLossPct"] = p.Value(g.Level, "sword_dash_%_consumed_blood_loss_to_deal_as_life_loss")
	s["RendingDashConsumePct"] = p.Value(g.Level, "sword_dash_consume_%_of_blood_loss")
	s["RendingDashLifeLossPerSecondPct"] = p.Value(g.Level, "sword_dash_blood_loss_percent_of_max_life_consumed_to_apply_1_sec_life_loss")
	if p.Has("kill_enemy_on_hit_if_under_10%_life") {
		rank := [...]string{"normal_and_magic", "normal_and_magic", "rare", "unique"}[enemyRank(m)]
		charges := p.Value(g.Level, "skill_grant_X_frenzy_charges_against_"+rank+"_monsters")
		r.Modifiers.Add("Cull", modifier.Base, 1, source)
		r.Modifiers.Add("CullStrikeFrenzy", modifier.Base, charges, source)
		prepareCull(m, r)
	}
	if a.ID == uniqueRendingDash {
		assumption(r, source, "Выбрана версия рывка от предмета. Для неё применяются свойства выданного действия без добивания и зарядов обычного камня. Наличие источника выдачи в экипировке не подтверждено.")
	}
}

func (f *fight) dashContact(g *damageGroup) bool {
	if g.damage.Stats["RendingDashHits"] == 0 || f.arena.dead || g.dash.landed.take(min(1, g.damage.ExpectedHits())) == 0 {
		return false
	}
	b := &f.arena
	s := g.damage.Stats
	if s["CullThresholdPct"] > 0 && !math.IsInf(b.cap, 1) {
		s["SupportCullLifePct"] = 100 * (b.cap - b.missing) / b.cap
	}
	f.activateWinds(g)
	if b.stock > 0 {
		f.dashBlood(g)
	}
	return true
}

func (f *fight) dashBlood(g *damageGroup) {
	b, s := &f.arena, g.damage.Stats
	amount := f.spendBloodLoss(b.stock * s["RendingDashConsumePct"] / 100)
	b.dashPending += amount * s["RendingDashBloodToLifeLossPct"] / 100
	if math.IsInf(b.cap, 1) {
		f.gems.stats["DashMissingLife"] = 1
		return
	}
	b.dashRate = b.cap * s["RendingDashLifeLossPerSecondPct"] / 100
}

func (b *arenaBloodLoss) advanceDashLoss(now float64) {
	if b.dead || b.dashPending <= 0 {
		return
	}
	loss := min(b.dashPending, (now-b.last)*b.dashRate, b.cap-b.missing)
	b.dashPending -= loss
	b.dashLost += loss
	b.lose(loss, false)
}

// Потеря здоровья не является попаданием, не порождает новый запас крови
// и не увеличивает показатели урона или похищения от удара.
func (f *fight) finishDash(g *damageGroup) {
	s := g.damage.Stats
	if !f.culled && s["SupportCullLifePct"] > 0 && s["SupportCullLifePct"] <= s["CullThresholdPct"] {
		f.cullingHit(g)
		f.arena.dead = true
		return
	}
	if n := g.bonus("CullStrikeFrenzy"); f.arena.dead && n > 0 {
		f.charges.grant(f.now, g, frenzy, n)
	}
}
