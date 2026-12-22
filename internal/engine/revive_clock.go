package engine

import (
	"fmt"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	sacrificeAction = "SacrificePlayer"
	marchAction     = "EternalMarchPlayer"
)

func petQuality(id string) bool {
	return id == beetleSwarmAction || id == manifestAction || id == tameAction || id == sacrificeAction || id == marchAction
}

type reviveClock struct {
	clerics                       clericClock
	packs                         []*minionPack
	fallen                        int
	delay, due, marchReady, retry float64
	sacrifice                     bool
}

func revivalAura(r *calculation.Result, a clientmeta.Action, g build.Gem, value func(string) float64, source string) {
	if a.ID == sacrificeAction {
		r.Stats["SkeletonSacrifice"] = 1
		r.Modifiers.Add("MinionReviveSpeed", modifier.More, value("harvester_minion_resummon_speed_+%_final"), source)
		assumption(r, source, "Первыми используются трупы поблизости, затем живые скелеты в порядке групп. Возвращаются одновременно по общему таймеру.")
		return
	}
	r.Stats["MarchLifePct"] = value("skill_eternal_march_life_per_ward_spent_%")
	r.Stats["MarchMaxWard"] = value("skill_eternal_march_maximum_ward_cost")
	r.Stats["MarchCooldown"] = float64(a.Cooldown[g.Level][1]) / 1000
	assumption(r, source, "Вечный марш в первую очередь возвращает скелетов с наибольшим максимальным здоровьем. Нужен запас оберега на полное возрождение.")
}
func (f *fight) setupRevival(m build.Model, r *calculation.Result, groups []*damageGroup) {
	v := &f.gems.revival
	s := r.Stats
	v.prepareClerics(m, r, groups, f.seconds)
	v.sacrifice = s["SkeletonSacrifice"] > 0
	v.delay = configured(m, "minionReviveSeconds", 8) / max(.01, r.Modifiers.Resolve("MinionReviveSpeed", nil).Apply(1, modifier.Exact))
	for _, g := range groups {
		if g.id == clientmeta.ClericGem || !g.minion || g.rate <= 0 || !clientmeta.HasTag(g.id, "CreatesSkeletonMinion") {
			continue
		}
		if configured(m, "initialDeadMinions", 0) <= 0 && len(v.clerics.units) == 0 && !v.sacrifice && s["MarchLifePct"] <= 0 && g.bonus("RevivalCold") == 0 {
			continue
		}
		v.addPack(g, m, r)
	}
	if len(v.packs) == 0 {
		f.reviveStep()
		if s["MarchLifePct"] > 0 {
			missing(r, "gem.march", "Для возрождения нужны постоянные приспешники с известным профилем.")
		}
		return
	}
	s["SkeletonReviveDelay"] = v.delay
	v.kill(int(configured(m, "initialDeadMinions", 0)), 0)
	f.reviveStep()
}

func (v *reviveClock) addPack(g *damageGroup, m build.Model, r *calculation.Result) {
	s := g.damage.Stats
	p := &minionPack{count: int(s["MinionCount"]), rate: s["MinionAttackRate"], group: g}
	p.life = g.damage.Mods.Resolve("MinionLife", nil).Apply(configured(m, "minionLifeBase", configured(m, "deadMinionLife", 0)), modifier.Floor)
	if m.Config["minionLifeBase"].Value == "" && s["MinionMaximumLife"] > 0 {
		p.life = s["MinionMaximumLife"]
	}
	if r.Stats["MarchLifePct"] > 0 && (p.life <= 0 || r.Stats["MaxRunicWard"] <= 0) {
		missing(r, fmt.Sprintf("gem.%d.revive", g.index), "Для Вечного марша укажите здоровье скелета и источник рунического оберега.")
	}
	p.setRecent(m)
	v.packs = append(v.packs, p)
	g.pack = p
}
func (v *reviveClock) boundary(end float64) float64 {
	if v.clerics.next > 0 {
		end = min(end, v.clerics.next)
	}
	if v.fallen > 0 {
		end = min(end, v.due)
		if v.retry > 0 {
			end = min(end, v.retry)
		}
	}
	for _, p := range v.packs {
		if p.next > 0 {
			end = min(end, p.next)
		}
	}
	return end
}
func (t *gemTimeline) availableCorpses() int {
	n := t.corpses
	if t.revival.sacrifice {
		for _, p := range t.revival.packs {
			n += p.count - p.dead
		}
	}
	return n
}
func (f *fight) spendCorpses(n int) {
	corpses := min(n, f.gems.corpses)
	f.gems.corpses -= corpses
	if n > corpses && f.gems.revival.sacrifice {
		used := f.gems.revival.kill(n-corpses, f.now)
		f.gems.add("SkeletonsSacrificed", float64(used))
		f.reviveStep()
	}
}

// Первая смерть запускает таймер. Вторая добавляет половину периода,
// третья — треть. Оставшееся время ограничено одним полным периодом.
func (v *reviveClock) kill(n int, now float64) int {
	total := 0
	for _, p := range v.packs {
		take := min(n-total, p.count-p.dead)
		if take <= 0 {
			continue
		}
		p.change(now, take)
		for range take {
			v.fallen++
			v.due = min(now+v.delay, max(now, v.due)+v.delay/float64(v.fallen))
		}
		total += take
	}
	return total
}

func (f *fight) reviveStep() {
	v := &f.gems.revival
	defer v.clericStep(f.now, f.seconds, f.gems.stats)
	for _, p := range v.packs {
		p.freezeHit(f)
	}
	if v.fallen == 0 {
		return
	}
	if f.now+timeEpsilon >= v.due {
		for _, p := range v.packs {
			p.change(f.now, -p.dead)
		}
		f.gems.add("SkeletonsRevived", float64(v.fallen))
		v.fallen, v.due = 0, 0
		v.retry = 0
		return
	}
	if f.gems.stats["MarchLifePct"] > 0 {
		f.tryMarch()
	}
}

// Перепроверяем оберег на границе перезарядки и в момент накопления
// первой доступной цены. Расход или мгновенное пополнение меняют прогноз.
func (f *fight) tryMarch() {
	v := &f.gems.revival
	v.retry = 0
	if v.marchReady <= f.now+timeEpsilon {
		f.eternalMarch()
	}
	if v.fallen == 0 {
		return
	}
	if v.marchReady > f.now+timeEpsilon {
		v.retry = v.marchReady
		return
	}
	regen := f.chainState.regen
	if regen <= 0 {
		return
	}
	s := f.gems.stats
	ward := *f.chainState.pool(f)
	price := math.Inf(1)
	for _, p := range v.packs {
		if p.dead > 0 && p.life > 0 {
			price = min(price, math.Ceil(100*p.life/s["MarchLifePct"]))
		}
	}
	if price <= min(f.chainState.capacity, s["MarchMaxWard"]) && price > ward+timeEpsilon {
		v.retry = f.now + (price-ward)/regen
	}
}

func (f *fight) riteReady(id string) float64 {
	if id == profaneRitual || id == feast {
		return f.corpseReady()
	}
	return f.seconds
}

func (f *fight) corpseReady() float64 {
	next := f.nextQueenCorpse(f.seconds)
	for _, v := range f.gems.offers.rituals {
		if v.saved > 0 {
			next = min(next, v.at)
		}
	}
	v := &f.gems.revival
	if v.sacrifice && v.fallen > 0 {
		next = v.boundary(next)
	}
	return next
}

func (f *fight) eternalMarch() {
	v, s := &f.gems.revival, f.gems.stats
	budget := min(*f.chainState.pool(f), s["MarchMaxWard"])
	ranked := slices.Clone(v.packs)
	slices.SortStableFunc(ranked, func(a, b *minionPack) int { return int(b.life - a.life) })
	spent := 0.
	for _, p := range ranked {
		if p.dead == 0 || p.life <= 0 {
			continue
		}
		price := math.Ceil(100 * p.life / s["MarchLifePct"])
		n := min(p.dead, int((budget-spent+timeEpsilon)/price))
		if n == 0 {
			continue
		}
		spent += price * float64(n)
		p.change(f.now, -n)
		f.gems.add("MarchRevived", float64(n))
		v.fallen -= n
	}
	if spent > 0 {
		f.spendSequenceWard(spent)
		f.gems.add("MarchWardSpent", spent)
		v.marchReady = f.now + s["MarchCooldown"]
		if v.fallen == 0 {
			v.due = 0
		}
	}
}
