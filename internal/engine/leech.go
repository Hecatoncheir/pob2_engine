package engine

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type leechEffect struct {
	rate, end float64
	retain    bool
}

type leechState struct {
	overflow            float64
	effects             []leechEffect
	generated, restored float64
}

func (p *poolBudget) leech(now float64, d native.SkillDamage, v native.LeechSource, resist float64) {
	if v.Speed <= 0 {
		return
	}
	amount := d.LeechHit(v, resist)
	p.addLeech(now, amount, v)
}

func (p *poolBudget) addLeech(now, amount float64, v native.LeechSource) {
	if amount <= 0 || v.Speed <= 0 {
		return
	}
	if p.overflow > 0 && p.current >= p.cap {
		amount *= 0.2
	}
	p.generated += amount
	if !v.Retain && p.current >= p.cap+p.overflow {
		return
	}
	duration := clientmeta.Recovery().LeechSeconds / v.Speed
	p.effects = append(p.effects, leechEffect{amount / duration, now + duration, v.Retain})
}

// Слабый эффект можно использовать до истечения его собственного срока,
// если более сильный уже закончился. При заполнении остатка обычные эффекты исчезают.
func (p *poolBudget) strongest(now float64) leechEffect {
	p.effects = slices.DeleteFunc(p.effects, func(e leechEffect) bool {
		return e.end <= now || (!e.retain && p.current >= p.cap+p.overflow)
	})
	var best leechEffect
	for _, e := range p.effects {
		if e.rate > best.rate {
			best = e
		}
	}
	return best
}

func (p *poolBudget) refill(from, to float64) {
	for from < to {
		e := p.strongest(from)
		end := to
		if e.rate > 0 {
			end = min(end, e.end)
		}
		if p.presence != nil {
			p.presence.record(from, end, p.current, p.regen+e.rate-p.loss)
		}
		p.recoverFor(end-from, e.rate)
		from = end
	}
	if p.current >= p.cap {
		p.strongest(to)
	}
}

// Потеря маны продолжается и при полном запасе. Ограничиваем
// итоговый баланс, а фактическое восстановление считаем отдельно.
func (p *poolBudget) recoverFor(seconds, leech float64) {
	// Выше обычного предела продолжает работать только похищение.
	if p.overflow > 0 && leech > 0 {
		p.recoverOverflow(seconds, leech)
		return
	}
	speed := p.regen + leech
	loss := min(p.current+seconds*speed, seconds*p.loss)
	amount := min(max(0, p.cap-p.current+loss), seconds*speed)
	p.current = max(0, p.current+amount-loss)
	p.lost += loss
	p.recovered += amount
	if speed > 0 {
		p.restored += amount * leech / speed
	}
}

func (p *poolBudget) recoverOverflow(seconds, leech float64) {
	normal := min(seconds, max(0, p.cap-p.current)/(p.regen+leech))
	regen := normal * p.regen
	amount := min(seconds*leech, max(0, p.cap+p.overflow-p.current-regen))
	p.current += regen + amount
	p.recovered += regen + amount
	p.restored += amount
}

// Обе кривые DefaultMonsterStats сверены по всем 100 уровням
// с monsterLeechResistanceTable из PoB 0.26.0. Сами значения берём из GGG.
func checkedLeechCurve(values []float64, build string) bool {
	if build != "27615557" || len(values) != 100 {
		return false
	}
	raw, err := json.Marshal(values)
	return err == nil && fmt.Sprintf("%x", sha256.Sum256(raw)) == "47d5f9e68447ab690489abdd44054b740af2ebc3bfdd3647234887815edd1c05"
}

func (f *fight) prepareRecovery(m build.Model, r *calculation.Result, groups []*damageGroup) {
	if r.Stats["OverflowLeech"] > 0 {
		f.life.overflow = math.Floor(r.Stats["Life"] / 2)
	}
	f.charges.setup(m, r, groups)
	f.charges.mana = &f.mana
	f.charges.maxMana = r.Stats["Mana"]
	f.setupFlasks(r, groups)
	table := clientmeta.Recovery().EstimatedResistance
	level := min(len(table), max(1, int(r.Stats["EnemyLevel"])))
	f.resistance = configured(m, "enemyLeechResistance", table[level-1]/100)
	anyLeech := f.hazards.kills.bloodLoss > 0 || f.arena.consumePct+f.arena.killPct > 0
	for _, g := range groups {
		if g.minion {
			continue
		}
		attack, spell := g.link != nil || len(clientmeta.Attacks(g.id)) > 0, clientmeta.IsSpell(g.id)
		g.life = g.damage.LeechSource("Life", configured(m, "lifeLeechPct", 0), attack, spell)
		g.mana = g.damage.LeechSource("Mana", configured(m, "manaLeechPct", 0), attack, spell)
		anyLeech = anyLeech || g.damage.Stats["ManaDrainBase"] > 0 || g.shattering != nil || g.damage.Stats["FontOfBloodPct"]+g.damage.Stats["FontOfManaPct"] > 0 || g.bonus("VampiricInterval")+g.bonus("VampiricEveryStrike") > 0 || g.life.All+g.life.Physical+g.mana.All+g.mana.Physical > 0
	}
	if !anyLeech {
		return
	}
	r.Stats["EnemyLeechResistance"] = f.resistance
	if m.Config["enemyLeechResistance"].Value == "" {
		if checkedLeechCurve(table, clientmeta.ClientBuild()) {
			r.Stats["EstimatedLeechResistance"] = f.resistance
			assumption(r, "rotation.leech", fmt.Sprintf("Базовое сопротивление похищению для уровня %d — %g%% по таблице клиента. Модификаторы конкретного противника можно задать в условиях.", level, f.resistance))
			return
		}
		warn(r, "rotation.leech", "Сопротивление похищению оценено по уровню цели. Назначение колонок клиента не подтверждено. В условиях можно указать известный процент.")
	}
}

func (f *fight) drain(g *damageGroup, d native.SkillDamage) {
	f.drainBoosted(g, d, false)
}

func (f *fight) drainBoosted(g *damageGroup, d native.SkillDamage, boost bool) {
	life, mana := g.life, g.mana
	if g.shattering != nil {
		life.Physical += g.shattering.leechActive
	}
	if !g.minion {
		life.Physical += f.gains.bloodFont.at(f.now)
		mana.Physical += f.gains.manaFont.at(f.now)
	}
	if mark := f.frost.mark; mark.active(f.now) && !g.minion && d.Stats["AttackDamagePct"] > 0 {
		life.Physical += mark.life
		mana.Physical += mark.mana
	}
	if f.passive.effects.ravenous(f.now) {
		life.Amount *= 2
	}
	if boost {
		life.Physical += 30
	}
	f.life.leech(f.now, d, life, f.resistance)
	f.mana.leech(f.now, d, mana, f.resistance)
}

func (p *poolBudget) reportLeech(s map[string]float64, name string, seconds float64) {
	s["Rotation"+name+"LeechGenerated"] = p.generated
	s["Rotation"+name+"Leeched"] = p.restored
	s[name+"LeechPerSecond"] = p.restored / seconds
	other := 0.
	if name == "Life" {
		other = s["PeriodicLifeRecovered"]
	}
	s["Rotation"+name+"Regenerated"] = math.Max(0, p.recovered-p.restored-other)
}
