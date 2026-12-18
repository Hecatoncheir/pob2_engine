package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const frostWallID = "Metadata/Items/Gems/SkillGemFrostWall"

const frozenLocusID = "Metadata/Items/Gem/SkillGemFrozenLocus"
const glacialBoltID = "Metadata/Items/Gem/SkillGemGlacialBolt"

type crystalPlan struct {
	crystalSupportState
	onlyOne, cry, awaitCry bool
	last                   float64
	explosions             float64
	count                  int
	delay, factor          float64
}

// Ручное и автоматическое сотворение запускают одинаковые эффекты.
func (g *damageGroup) prepareSpellEvents(m build.Model, r *calculation.Result) {
	g.preparePulses(m, r)
	g.prepareBomb(r, configured(m, "bombPulses", 1))
	if (g.id != glacialBoltID && g.id != frozenLocusID && g.id != frostWallID) || (g.id == frostWallID && g.variant > 1) {
		return
	}
	part, ok := g.crystalPart()
	if !ok {
		return
	}
	stats := part.Stats
	duration := g.damage.Mods.Resolve("SkillDuration", nil).Apply(stats["base_skill_effect_duration"]/1000, modifier.Exact)
	g.damage.Stats["CrystalLifetime"] = duration
	g.crystals = &crystalPlan{onlyOne: g.id == frozenLocusID}
	g.prepareCrystalSupports(m, r, part, duration)
	if g.crystals.replace {
		return
	}
	g.crystalDelay(m, r, stats, duration)
}

func (g *damageGroup) crystalPart() (clientmeta.Part, bool) {
	chain := clientmeta.Actions(g.id)
	if len(chain) == 0 || len(chain[0].Root.Parts) == 0 {
		return clientmeta.Part{}, false
	}
	part := chain[0].Root.Parts[0]
	if g.id == glacialBoltID {
		ammo, ok := clientmeta.Ammo(g.id)
		if !ok || len(ammo.Shot.Parts) < 2 {
			return clientmeta.Part{}, false
		}
		part = ammo.Shot.Parts[1]
	}
	return part, true
}
func (g *damageGroup) crystalDelay(m build.Model, r *calculation.Result, stats map[string]float64, duration float64) {
	delay := configured(m, "iceCrystalDelay", -1)
	if hasIceCry(m) {
		g.crystals.cry = true
		if delay < 0 || delay > duration {
			delay = duration
			g.crystals.awaitCry = true
			assumption(r, "rotation.crystalCry", "Кристаллы остаются до клича или до истечения их срока действия. Цель находится в области разрушения.")
		}
	}
	if delay < 0 {
		assumption(r, "rotation.crystals", "Не задан момент разрушения ледяных кристаллов. В ротации нет взрывов кристаллов. Для расчёта укажите задержку разрушения в условиях.")
		return
	}
	if delay > duration {
		assumption(r, "rotation.crystals", "Указанная задержка больше срока жизни кристаллов. Взрывов за время действия стены нет.")
		return
	}
	g.crystals.delay = delay
	g.crystals.count = int(configured(m, "wallSegments", 1))
	if g.crystals.onlyOne {
		g.crystals.count = 1
	}
	g.crystals.factor = 1
	if !g.crystals.awaitCry && delay < 0.5 && m.Config["iceCrystalSelf"].Value != "true" {
		g.crystals.factor += stats["ice_crystals_damage_+%_final_for_first_500_ms_when_not_killed_by_self"] / 100
	}
	g.damage.Stats["CrystalDamagePct"] = 100 * g.crystals.factor
	if g.crystals.awaitCry {
		return
	}
	assumption(r, "rotation.crystals", "От завершения сотворения до разрушения кристаллов проходит указанное время. Учитываются задевающие цель участки, без дополнительного взрыва от насыщения.")
}

// Каждый участок взрывается однократно. Разрушение и попадание могут
// произойти в момент завершения боя, но не за его пределами.
func (f *fight) placeCrystals(g *damageGroup, factor float64) {
	plan := g.crystals
	plan.cover(f, g)
	at := f.now + plan.delay
	plan.last = at
	if plan.count <= 0 || (!plan.cry && at > f.seconds+1e-9) {
		return
	}
	hit := g
	if g.shot != nil {
		hit = g.shot.secondary.hit
	}
	p := pulseStream{selfFactor: factor, expire: plan.awaitCry, crystal: plan, group: hit, at: at, count: plan.count, factor: plan.factor * factor}
	if at <= f.now+1e-9 {
		f.deliver(p)
		return
	}
	f.pulses = append(f.pulses, p)
}
