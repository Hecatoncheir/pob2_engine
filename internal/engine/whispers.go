package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"maps"
	"math"
	"slices"
)

const whispersAction = "WhispersOfTheDamnedPlayer"

type whispersState struct {
	until, share, others, power float64
	remaining                   int
	active                      map[*damageGroup]float64
}

func whispersStats(r *calculation.Result, a clientmeta.Action, g build.Gem, source string) {
	const gain = "dark_whispers_cry_gain_all_damage_%_as_chaos"
	p := a.Parts[0]
	s := r.Stats
	s["WhispersGainPct"] = p.Value(g.Level, gain) + a.QualityBonus(g.Quality, gain)
	s["WhispersSeconds"] = r.Modifiers.Resolve("Duration", nil).Apply((p.Value(g.Level, "base_skill_effect_duration")+r.Modifiers.Resolve("DurationMs", nil).Base)/1000, modifier.Exact)
	assumption(r, source+".targets", "В области клича находятся цель и указанные рядом враги. Мощь берётся из условий клича или из мощности цели. Повторный клич заменяет усиление. Потери здоровья других целей показаны отдельно от урона по основной.")
	warn(r, source+".share", "Для связанных целей учтены попадания. Передача постепенного урона хаосом и последовательность гибели связанных врагов не моделируются.")
}

func (p *rotationPlan) prepareWhispers(m build.Model, r *calculation.Result) {
	for _, g := range p.manual {
		if g.rite == nil || g.rite.id != whispersAction {
			continue
		}
		w := &p.fight.whispers
		w.others = math.Floor(configured(m, "nearbyEnemies", 0))
		w.power = p.fight.cry.power
		if _, ok := m.Config["warcryPower"]; !ok {
			w.power = max(w.power, configured(m, "enemyPower", 1))
		}
		for _, h := range p.groups {
			h.whisperGain = whisperGain(h, g.damage.Stats["WhispersGainPct"])
		}
		return
	}
}

func whisperGain(g *damageGroup, pct float64) float64 {
	if g.minion || !clientmeta.HasTag(g.id, "Attack") || g.damage.Stats["AttackDamagePct"] <= 0 {
		return 0
	}
	alt := calculation.Result{Stats: maps.Clone(g.damage.Stats), Modifiers: slices.Clone(g.damage.Mods)}
	alt.Modifiers.Add("GainChaos", modifier.Base, pct, whispersAction)
	kind := "melee"
	if clientmeta.HasTag(g.id, "Projectile") || clientmeta.HasTag(g.id, "RangedAttack") {
		kind = "projectileAttack"
	}
	if _, err := combinedHit(&alt, kind, "physical"); err != nil {
		return 0
	}
	return max(0, alt.Stats["ChaosAverage"]-g.damage.Stats["ChaosAverage"])
}

func (f *fight) whisper(g *damageGroup) {
	w := &f.whispers
	a := g.rite
	step := a.value("warcry_empowers_per_X_monster_power")
	power := min(g.cryPower(w.power), a.value("warcry_empowers_per_X_monster_power_mp_cap"))
	w.remaining = 0
	w.active = make(map[*damageGroup]float64)
	if step > 0 && power > 0 {
		w.remaining = max(1, int(math.Floor(power/step)))
	}
	w.until = f.now + g.damage.Stats["WhispersSeconds"]
	penalty := max(a.value("dark_whispers_cry_damage_shared_per_affected_target_+%_final_min"), (w.others+1)*a.value("dark_whispers_cry_damage_shared_per_affected_target_+%_final"))
	w.share = a.value("dark_whispers_cry_share_%_damage") * (1 + penalty/100) / 100
	f.gems.stats["WhispersSharePct"] = 100 * w.share
	f.gems.stats["WhispersGranted"] += float64(w.remaining)
}

func (f *fight) empowerWhispers(g *damageGroup, factor float64) {
	w := &f.whispers
	if g.whisperGain <= 0 || f.now >= w.until || g.uses <= 0 {
		return
	}
	if w.active[g] != g.uses {
		if w.remaining == 0 {
			return
		}
		w.remaining--
		w.active[g] = g.uses
		f.gems.stats["WhispersEmpowered"]++
	}
	g.conduitWeight += g.whisperGain * factor
	g.damage = withChaos(g.damage, g.whisperGain)
}

func (f *fight) shareWhispers(g *damageGroup) {
	w := &f.whispers
	if f.now >= w.until || w.others <= 0 {
		return
	}
	lost := g.damage.ChaosOnHit() * g.damage.ExpectedHits() * w.share
	if g.damage.Target.Shocked {
		lost *= 1 + clientmeta.Ailments().ShockPct/100
	}
	f.gems.stats["WhispersLifeLostPerOtherTarget"] += lost
	f.gems.stats["WhispersLifeLostTotal"] += lost * w.others
}
