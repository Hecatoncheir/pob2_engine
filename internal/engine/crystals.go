package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const frostWallID = "Metadata/Items/Gems/SkillGemFrostWall"

type crystalPlan struct {
	count         int
	delay, factor float64
}

// Ручное и автоматическое сотворение запускают одинаковые эффекты.
func (g *damageGroup) prepareSpellEvents(m build.Model, r *calculation.Result) {
	g.preparePulses(m, r)
	g.prepareBomb(r, configured(m, "bombPulses", 1))
	if g.id != frostWallID || g.variant > 1 {
		return
	}
	chain := clientmeta.Actions(g.id)
	if len(chain) == 0 || len(chain[0].Root.Parts) == 0 {
		return
	}
	stats := chain[0].Root.Parts[0].Stats
	duration := g.damage.Mods.Resolve("SkillDuration", nil).Apply(stats["base_skill_effect_duration"]/1000, modifier.Exact)
	g.damage.Stats["CrystalLifetime"] = duration
	g.crystals = &crystalPlan{}
	delay := configured(m, "iceCrystalDelay", -1)
	if delay < 0 {
		assumption(r, "rotation.crystals", "Не задан момент разрушения Стены льда. В ротации нет взрывов кристаллов. Для расчёта укажите задержку разрушения в условиях.")
		return
	}
	if delay > duration {
		assumption(r, "rotation.crystals", "Указанная задержка больше срока жизни кристаллов. Взрывов за время действия стены нет.")
		return
	}
	g.crystals.delay = delay
	g.crystals.count = int(configured(m, "wallSegments", 1))
	g.crystals.factor = 1
	if delay < 0.5 && m.Config["iceCrystalSelf"].Value != "true" {
		g.crystals.factor += stats["ice_crystals_damage_+%_final_for_first_500_ms_when_not_killed_by_self"] / 100
	}
	g.damage.Stats["CrystalDamagePct"] = 100 * g.crystals.factor
	assumption(r, "rotation.crystals", "От завершения сотворения до разрушения кристаллов проходит указанное время. Учитываются задевающие цель участки, без дополнительного взрыва от насыщения.")
}

// Каждый участок взрывается однократно. Разрушение и попадание могут
// произойти в момент завершения боя, но не за его пределами.
func (f *fight) placeCrystals(g *damageGroup, factor float64) {
	plan := g.crystals
	at := f.now + plan.delay
	if plan.count <= 0 || at > f.seconds+1e-9 {
		return
	}
	p := pulseStream{group: g, at: at, count: plan.count, factor: plan.factor * factor}
	if at <= f.now+1e-9 {
		f.deliver(p)
		return
	}
	f.pulses = append(f.pulses, p)
}
