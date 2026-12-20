package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type packFight struct {
	predator                *predatorState
	kind                    string
	profile                 clientmeta.Companion
	moon                    *lunarBlessing
	firstDeath, jump, blast float64
	near                    bool
}

func newPackFight(m build.Model, g *damageGroup) *packFight {
	id := clientmeta.Actions(g.id)[0].Root.ID
	profile, _ := clientmeta.Pack(id)
	b := &packFight{kind: id, profile: profile, near: m.Config["outsidePackArea"].Value != "true", firstDeath: math.Inf(1)}
	switch id {
	case wolfPack:
		b.jump = configured(m, "wolfLeapTravel", 0) * profile.Command.Stats["skill_added_attack_time_by_distance_ms"] / 1000
	case werewolfPack:
		b.blast = deathCold(g, profile.Command)
	}
	return b
}

func deathCold(g *damageGroup, skill clientmeta.CreatureSkill) float64 {
	d := g.damage
	level := int(d.Stats["MinionLevel"])
	lo := skill.Value(level, "spell_minimum_base_cold_damage")
	hi := skill.Value(level, "spell_maximum_base_cold_damage")
	scale := d.Mods.Resolve("MinionDamage", nil)
	scale.Increased += d.Mods.Resolve("CompanionDamage", nil).Increased
	return scale.Apply((lo+hi)/2, modifier.Exact)
}

type packEvents struct {
	marked                         float64
	strikes, leaps, deaths, spawns int
	impacts                        []float64
	cold, blessing, last           float64
}

// У каждого зверя свои часы появления, атаки и перезарядки.
// Перенос урона героя может убить только первого защитника.
func (b *packFight) run(p *fightingPet, g *damageGroup, s map[string]float64, key string, end float64) native.Contribution {
	var v packEvents
	for i := range p.count {
		start := float64(i) * p.spawnGap
		if start >= end {
			break
		}
		death := p.deathAt(i)
		v.spawns++
		v.last = start
		b.attacks(&v, p, start, min(end, death))
		if death <= end+timeEpsilon {
			v.deaths++
			if b.kind == werewolfPack && b.near {
				v.cold += b.blast * (1 + b.gain(death)/100)
			}
		}
	}
	p.ordinary, p.special = v.strikes-v.leaps, v.leaps
	out := p.base.contribution(float64(v.strikes)+v.marked, end)
	res := max(0, 1-g.damage.Target.Resist["Cold"]/100)
	out.Parts.Add("Cold", (v.cold+v.blessing)*res/end)
	out.Hits = out.Parts.Total()
	b.report(v, s, key, end, res)
	return out
}

func (b *packFight) gain(at float64) float64 {
	if b.kind == hyenaPack || b.moon == nil {
		return 0
	}
	return b.moon.at(at)
}

func (b *packFight) leapReady(at, next, ready float64, cursor *int) bool {
	if b.kind == wolfPack && b.predator.commanded(at, next, cursor) {
		return true
	}
	return b.jump > 0 && at+timeEpsilon >= ready
}

func (b *packFight) attacks(v *packEvents, p *fightingPet, at, end float64) {
	if p.rate <= 0 {
		return
	}
	cmd := 0
	ready := at
	for v.strikes < eventLimit {
		next := at + 1/p.rate
		leap := b.leapReady(at, next, ready, &cmd)
		if leap {
			next += b.jump
		}
		if next > end+timeEpsilon {
			return
		}
		if leap {
			v.leaps++
			ready = at + b.profile.Command.CooldownMS/1000
		}
		b.strike(v, p, next)
		at = next
	}
}

func (b *packFight) strike(v *packEvents, p *fightingPet, at float64) {
	v.strikes++
	if b.kind == hyenaPack {
		v.impacts = append(v.impacts, at)
	}
	factor := b.predator.factor(at)
	v.marked += factor - 1
	v.blessing += p.base.average * b.gain(at) / 100 * factor
}

func (b *packFight) report(v packEvents, s map[string]float64, k string, end, res float64) {
	s[k+"CompanionDeaths"] = float64(v.deaths)
	s[k+"LunarAttackColdDPS"] = v.blessing * res / end
	switch b.kind {
	case hyenaPack:
		b.hyena(v, s, k, end)
	case werewolfPack:
		if b.near {
			s[k+"DeathExplosions"] = float64(v.deaths)
		}
		s[k+"ExplosionColdDPS"] = v.cold * res / end
		s[k+"ExplosionBaseCold"] = b.blast
	case wolfPack:
		s[k+"LeapRadius"] = b.profile.Command.Stats[areaRadius]
		s[k+"LeapCooldown"] = b.profile.Command.CooldownMS / 1000
	}
}

func (b *packFight) hyena(v packEvents, s map[string]float64, k string, end float64) {
	// KeywordPopups 27491293 — стандартное сковывание на 4 с.
	if b.near && v.spawns > 0 {
		s[k+"HinderShouts"] = float64(v.spawns)
		s[k+"HinderSeconds"] = min(end, v.last+4)
		s[k+"HinderSlowPct"] = 30
	}
	maim := clientmeta.Hazards().Maim
	chance := b.profile.Basic.Stats["maim_on_hit_%"]
	seconds := expectedDebuff(v.impacts, end, maim[2], chance/100)
	s[k+"MaimChancePct"] = chance
	s[k+"MaimSeconds"] = seconds
	s[k+"MaimSlowPct"] = maim[0]
	s[k+"MaimEvasionReductionPct"] = maim[1]
	s[k+"MeanEvasionReductionPct"] = maim[1] * seconds / end
}

// При n успешных ударах в предыдущие duration секунд вероятность
// отсутствия эффекта равна (1-p)^n. Продления не складывают замедление.
func expectedDebuff(times []float64, end, duration, chance float64) float64 {
	if chance <= 0 || duration <= 0 || len(times) == 0 {
		return 0
	}
	slices.Sort(times)
	total, at := 0., 0.
	first, last := 0, 0
	for at < end {
		next := end
		if last < len(times) {
			next = min(next, times[last])
		}
		if first < last {
			next = min(next, times[first]+duration)
		}
		total += (next - at) * (1 - math.Pow(1-chance, float64(last-first)))
		at = next
		last = through(times, last, at, 0)
		first = through(times[:last], first, at, duration)
	}
	return total
}

func through(times []float64, from int, at, delay float64) int {
	for from < len(times) && times[from]+delay <= at {
		from++
	}
	return from
}

func (p *fightingPet) deathAt(i int) float64 {
	if i == 0 {
		return min(p.uptime, p.pack.firstDeath)
	}
	return float64(i)*p.spawnGap + p.uptime
}

// Считаем только попадания до текущей атаки героя. Увечье может
// продолжаться за пределами времени жизни наложившей его гиены.
func (p *fightingPet) recentStrikes(now, duration float64) int {
	count := 0
	for i := range p.count {
		start := float64(i) * p.spawnGap
		strikes := func(at float64) int {
			span := min(at, p.deathAt(i)) - start
			return int(math.Floor(max(0, span*p.rate) + timeEpsilon))
		}
		count += strikes(now) - strikes(now-duration)
	}
	return count
}

func (f *fight) maimedChance(s map[string]float64, blind, base float64) float64 {
	if len(f.gems.hyenas) == 0 && f.gems.wolfMaim.at(f.now) == 0 {
		return base
	}
	maim := clientmeta.Hazards().Maim
	none := 1.
	if f.gems.wolfMaim.at(f.now) > 0 {
		none = 0
	}
	for _, p := range f.gems.hyenas {
		chance := p.pack.profile.Basic.Stats["maim_on_hit_%"] / 100
		n := p.recentStrikes(f.now, maim[2])
		none *= math.Pow(1-chance, float64(n))
	}
	evasion := s["EnemyEvasion"] * (1 - blind/100) * (1 - maim[1]/100)
	improved := rules.Number("player_hit_chance", s["EffectiveAccuracy"], evasion)
	return base + max(0, improved-base)*(1-none)
}
