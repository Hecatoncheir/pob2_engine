package engine

import (
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const pounceGem = "Metadata/Items/Gems/SkillGemWolfPounce"

// Стая считается после боя. Сохраняем моменты приказов и действия метки,
// чтобы не применять последнюю метку задним числом.
type predatorState struct {
	packs  []*fightingPet
	orders []float64
	marks  []lunarWindow
	wolves []float64
}

func (p *predatorState) factor(at float64) float64 {
	if p == nil {
		return 1
	}
	for i := len(p.marks) - 1; i >= 0; i-- {
		v := p.marks[i]
		if at >= v.start && at < v.end {
			return 1 + v.bonus/100
		}
	}
	return 1
}

func (p *predatorState) commanded(start, end float64, cursor *int) bool {
	if p == nil {
		return false
	}
	for *cursor < len(p.orders) && p.orders[*cursor] < start-timeEpsilon {
		(*cursor)++
	}
	if *cursor == len(p.orders) || p.orders[*cursor] >= end-timeEpsilon {
		return false
	}
	(*cursor)++
	return true
}

func (p *predatorState) nearby(now float64) float64 {
	n := len(p.wolves)
	for _, pack := range p.packs {
		for i := range pack.count {
			if float64(i)*pack.spawnGap <= now && now < pack.deathAt(i) {
				n++
			}
		}
	}
	return float64(n)
}

type wolfHunt struct {
	replacement                                       *handEffects
	wolf                                              *damageGroup
	duration, death, per, cap, allies, life, interval float64
	limit, count                                      int
}

func (a *actionSeries) prepareHunt(m build.Model, r *calculation.Result) {
	h := &wolfHunt{}
	a.predator = h
	a.hits[0].damage.Stats["ChainHitRadius"] = a.root(areaRadius) * areaScale(a.owner.damage.Mods, 0, 0)
	for i, g := range m.Groups[a.owner.index-1].Gems[1:] {
		action, ok := handSocket(g.ID)
		if !g.Enabled || !ok || !action.Has("Mark") {
			continue
		}
		if h.replacement == nil {
			h.replacement = &handEffects{}
		}
		g.Level = equippedSpellLevel(g, r.Modifiers)
		h.replacement.addMark(r, g, action, 0, a.owner.index, gemSource(a.owner.index, i+2, g))
	}
	if h.replacement != nil {
		return
	}
	mark, summon := a.Linked[1], a.Linked[2]
	mods := a.owner.damage.Mods
	effect := mods.Resolve("MarkEffect", nil)
	h.per = effect.Apply(a.value(mark, "skill_wolf_mark_damage_taken_+%_per_nearby_enemy"), modifier.Floor)
	h.cap = effect.Apply(a.value(mark, "skill_wolf_mark_damage_taken_+%_cap"), modifier.Floor)
	h.duration = effectSeconds(mods, a.value(mark, effectTime))
	h.death = configured(m, "markDeathSeconds", 0)
	h.allies = 1 + configured(m, "predatorAllies", 0)
	h.limit = int(a.value(summon, "number_of_wolves_allowed"))
	h.count = 1
	if m.Config["enemyUnique"].Value == "true" {
		h.count += int(a.value(summon, "skill_cross_slash_triggered_summon_+_wolves_if_unique"))
	}
	r.Stats["PredatorPerEnemyPct"] = h.per
	r.Stats["PredatorCapPct"] = h.cap
	r.Stats["PredatorWolfLimit"] = float64(h.limit)
	if h.death > 0 && h.death < h.duration {
		a.prepareSummonedWolf(m, r)
	}
}

func (a *actionSeries) prepareSummonedWolf(m build.Model, r *calculation.Result) {
	h := a.predator
	level := packLevel(m, a.level)
	table := clientmeta.Summons().Damage
	profile, ok := clientmeta.Pack(wolfPack)
	if !ok || level < 1 || level > len(table) {
		missing(r, fmt.Sprintf("gem.%d.wolf", a.owner.index), "Нет профиля волка для выбранного уровня.")
		return
	}
	d := a.owner.damage
	d.Stats = map[string]float64{
		"PetPhysical": configured(m, "minionBaseHit", packBase(table[level-1], profile.DamagePct)),
		"PetCrit":     configured(m, "minionCritChance", profile.CritPct), "PetAttackSeconds": profile.AttackMS / 1000}
	g := &damageGroup{id: "WolfPounceSummonWolfPlayer", index: a.owner.index, automatic: true, damage: d}
	pet := newFightingPet(m, r, g)
	if pet.rate <= 0 {
		return
	}
	h.interval = 1 / pet.rate
	h.life = pet.uptime
	pet.base.wolf = true
	g.actor = &pet.base
	h.wolf = g
	a.hits = append(a.hits, g)
}

func (a *actionSeries) pounce(f *fight) {
	p := &f.gems.predator
	p.orders = append(p.orders, f.now)
	before := a.hits[0].strikes
	a.react(f, 0, f.now, 1)
	if a.hits[0].strikes == before || a.hits[0].damage.ExpectedHits() <= 0 {
		return
	}
	delay := a.root("wolf_pounce_mark_shockwave_delay_ms") / 1000
	f.queueAttack(scheduledAttack{at: f.now + delay, event: a.predator.mark})
}

func (h *wolfHunt) mark(f *fight) {
	p := &f.gems.predator
	if len(p.marks) > 0 {
		prior := &p.marks[len(p.marks)-1]
		prior.end = min(prior.end, f.now)
	}
	if h.replacement != nil {
		h.replacement.onHit(f)
		return
	}
	p.wolves = slices.DeleteFunc(p.wolves, func(end float64) bool { return end <= f.now })
	bonus := min(h.cap, h.per*(h.allies+p.nearby(f.now)))
	end := f.now + h.duration
	if h.death > 0 && h.death < h.duration {
		end = f.now + h.death
		id := len(p.marks) + 1
		f.queueAttack(scheduledAttack{at: end, event: func(f *fight) {
			if id == len(p.marks) {
				h.summon(f)
			}
		}})
	}
	p.marks = append(p.marks, lunarWindow{f.now, end, bonus})
	f.gems.add("PredatorMarks", 1)
	f.gems.stats["PredatorDamageTakenPct"] = bonus
}

func (h *wolfHunt) summon(f *fight) {
	p := &f.gems.predator
	p.wolves = slices.DeleteFunc(p.wolves, func(end float64) bool { return end <= f.now })
	if h.wolf == nil || h.interval <= 0 {
		return
	}
	n := max(0, min(h.count, h.limit-len(p.wolves)))
	end := min(f.seconds, f.now+h.life)
	for range n {
		p.wolves = append(p.wolves, end)
	}
	f.gems.add("PredatorWolvesSummoned", float64(n))
	if n > 0 {
		h.queueWolfAttack(f, end, float64(n))
	}
}

func (h *wolfHunt) queueWolfAttack(f *fight, end, n float64) {
	at := f.now + h.interval
	if at > end+timeEpsilon || h.wolf.strikes >= eventLimit {
		return
	}
	f.queueAttack(scheduledAttack{at: at, event: func(f *fight) {
		f.actorAttack(h.wolf, f.now, n)
		h.queueWolfAttack(f, end, n)
	}})
}
