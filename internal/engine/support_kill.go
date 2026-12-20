package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Состояние погибающего противника отделено от основной цели ротации.
// Его яд живёт только до убийства, а области на земле могут пережить его.
type killEffect struct {
	distance, radius, life, percent float64
	seconds, area, capPercent       float64
	lastCloudDamage                 float64
	poison                          poisonSeries
	victim                          *damageGroup
	zones                           []icyZone
}

type icyZone struct{ start, end, dps float64 }

func (v *childAttack) prepareKill(m build.Model, r *calculation.Result, owner *damageGroup, a clientmeta.Action, root clientmeta.Part, source string) {
	part := a.Parts[0]
	s := part.Stats
	state := &killEffect{
		distance: configured(m, "supportKillDistance", 0),
		radius:   s["active_skill_base_area_of_effect_radius"] / 10,
		life:     configured(m, "corpseLife", 0),
	}
	v.kill = state
	d := owner.damage
	d.Target = singleTarget(d.Target)
	v.hit = &damageGroup{id: a.ID, index: owner.index, automatic: true, damage: d}
	if v.event == onShatter {
		v.qualify = m.Config["enemyFrozen"].Value == "true"
		state.life = configured(m, "lifeBeforeShatter", state.life)
		state.percent = s["frozen_overkill_damage_%_dealt_per_second_as_icy_vortex"]
		state.seconds = d.Mods.Resolve("SkillDuration", nil).Apply(s["base_skill_effect_duration"]/1000, modifier.Exact)
		v.hit.damage.DotType = "Cold"
		v.hit.damage.Stats = map[string]float64{}
		assumption(r, source, "Замороженный противник разбивается от последнего удара. Для избыточного урона берётся здоровье перед ударом или полный запас погибшего врага. В пересечении ледяных областей действует сильнейшая.")
	} else {
		if !v.preparePlague(a, root) {
			warn(r, source, "Не определены параметры вспышки чумы.")
			return
		}
		assumption(r, source, "Яд усиленных попаданий накапливает чуму до гибели врага. При одновременных убийствах предполагается одинаковое накопление. Защита врага соответствует основной цели.")
	}
	if v.qualify && max(configured(m, "baseKills", 0), configured(m, "dismemberKills", 0)) > 0 && state.life <= 0 {
		missing(r, "corpseLife", "Укажите здоровье погибающего врага для расчёта эффекта убийства.")
	}
	owner.children = append(owner.children, v)
}

func (v *childAttack) killHit(f *fight, g *damageGroup, kills float64) {
	k := v.kill
	if k == nil || !v.qualify || k.life <= 0 {
		return
	}
	if v.event == onShatter {
		if kills > 0 {
			v.shatter(f, g, kills)
		}
		return
	}
	k.poison.advance(f.now)
	if g.gas != nil {
		k.victim.poisonDamage = max(0, g.poisonDamage-k.lastCloudDamage)
	}
	if kills > 0 {
		v.plagueBurst(f, kills)
		k.victim.poisonDamage = 0
		k.lastCloudDamage = g.poisonDamage
		k.poison.doses = nil
		return
	}
	if g.burst != nil {
		k.poison.add(k.victim, *g.burst, min(1, g.damage.ExpectedHits()))
	}
	hit := g.damage.PoisonHit()
	k.poison.add(k.victim, hit, hit.Chance*max(1, g.damage.Target.HitsPerUse))
}

func (v *childAttack) shatter(f *fight, g *damageGroup, n float64) {
	k := v.kill
	base := max(0, g.damage.DamageOnHit()-k.life) * k.percent / 100
	v.casts += n
	if base <= 0 || k.distance > k.radius+timeEpsilon {
		return
	}
	k.zones = append(k.zones, icyZone{f.now, min(f.now+k.seconds, f.seconds), base})
	f.gems.add("FrozenVortexOverkill", n*(g.damage.DamageOnHit()-k.life))
}

// Интервалы одинаковой длительности поступают по времени. Слабые области
// перед новым, более сильным вихрем уже не смогут стать самыми сильными.
func (v *childAttack) finishVortex(seconds float64, s map[string]float64) {
	var active []icyZone
	var from, total float64
	advance := func(until float64) {
		for len(active) > 0 {
			top := active[0]
			total += top.dps * max(0, min(until, top.end)-from)
			from = min(until, top.end)
			if top.end > until {
				return
			}
			active = active[1:]
		}
		from = until
	}
	for _, z := range v.kill.zones {
		advance(z.start)
		for len(active) > 0 && active[len(active)-1].dps <= z.dps {
			active = active[:len(active)-1]
		}
		active = append(active, z)
	}
	advance(seconds)
	v.hit.damage.Stats["DotDPS"] = total / seconds
	s["FrozenVortexDPS"] += v.hit.damage.OngoingDPS()
}

func (v *childAttack) plagueBurst(f *fight, n float64) {
	k := v.kill
	limit := k.life * k.capPercent / 100
	stored := min(limit, k.victim.poisonDamage*k.percent/100)
	if stored <= 0 {
		return
	}
	f.gems.add("PlagueStored", stored*n)
	radius := k.radius * math.Sqrt(1+k.area*stored/limit/100)
	f.gems.stats["PlagueBurstRadius"] = radius
	s := v.hit.damage.Stats
	v.stock.refill(f.now, s)
	for range min(int(n), v.stock.stock) {
		v.stock.take(f.now, s)
		v.casts++
		if k.distance <= radius+timeEpsilon {
			f.extraStrike(v.hit, stored)
		}
	}
}

func (v *childAttack) preparePlague(a clientmeta.Action, root clientmeta.Part) bool {
	part := a.Parts[0]
	s := part.Stats
	v.qualify = true
	v.kill.victim = &damageGroup{}
	v.kill.capPercent = root.Stats["support_bursting_plague_max_value_%_of_max_life"]
	v.kill.percent = root.Stats["support_bursting_plague_store_%_poison_applied_magnitude_towards_burst"]
	v.kill.area = s["plague_burst_area_+%_final_maximum"]
	base := s["plague_burst_%_stored_value_to_deal_as_physical_damage"] / 100
	part.Critical = map[int]float64{1: s["additional_base_critical_strike_chance"]}
	v.hit.damage = triggeredDamage(v.hit.damage, part, 1, base, "Physical", "secondary")
	v.hit.damage.Mods.Add("CannotPoison", modifier.Base, 1, a.ID)
	v.weightedAverage = true
	if !v.prepareCooldown(a, 1) {
		return false
	}

	return v.kill.capPercent > 0 && v.kill.percent > 0 && v.stock.stock > 0
}
