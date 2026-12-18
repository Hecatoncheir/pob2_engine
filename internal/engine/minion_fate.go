package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

const unearthGem = "Metadata/Items/Gem/SkillGemUnearth"

// Действие этих поддержек относится к самим приспешникам, а не к удару
// героя при призыве. Для неизвестных профилей сохраняем диагностику.
var fateOps = map[string]supportOp{
	"gain_unholy_might_for_X_ms_on_command":                                 flat("CommandOwnerMightMS"),
	"minion_gain_unholy_might_for_X_ms_on_command":                          flat("CommandMinionMightMS"),
	"infernal_legion_minion_burning_effect_radius":                          flat("LegionRadius"),
	"minion_fire_damage_%_of_maximum_life_taken_per_minute":                 flat("LegionSelfBurn"),
	"minion_fire_damage_resistance_%":                                       flat("LegionFireResistance"),
	"support_minions_ignite_for_%_max_life":                                 flat("LegionIgnitePct"),
	"explode_on_low_life_%_maximum_life_to_deal":                            flat("MinionBurstPct"),
	"recoup_mana_%_on_minion_death":                                         flat("MinionDeathManaPct"),
	"support_last_gasp_duration_ms":                                         flat("LastGaspMS"),
	"support_last_gasp_attack_and_cast_speed_+%_while_undying":              flat("LastGaspSpeed"),
	"support_last_gasp_minion_soul_eater_while_undying":                     flat("LastGaspSoulEater"),
	"minion_command_skill_cooldown_speed_+%":                                inc("CommandRecovery"),
	"support_minion_damage_with_non_command_skills_+%_final":                more("MinionOrdinaryDamage"),
	"minion_on_death_heal_nearby_minions_for_%_of_life_and_remove_ailments": flat("DeathmarchHealPct"),
	"minion_on_death_heal_radius":                                           flat("DeathmarchRadius"),
}

func (a supportAction) fateSupport(active string, g build.Gem) bool {
	p, ok := supportPart(g.ID)
	if !ok {
		return false
	}
	keys := actionKeys(p)
	for _, key := range keys {
		if fateOps[key] == nil {
			return false
		}
	}
	if len(keys) == 0 {
		return false
	}
	if _, known := clientmeta.Summon(active); !known && active != unearthGem {
		return false
	}
	flat("MinionFate")(a, 1)
	for _, k := range keys {
		value := p.Value(g.Level, k)
		if p.Has(k) {
			value = 1
		}
		fateOps[k](a, value)
	}
	return true
}

type minionFate struct {
	death, burstAt, burstDamage      float64
	igniteDPS, explosions, auraDelay float64
	fire                             dotWindow
	constructs                       int
	duration                         float64
}

func (p *rotationPlan) planFate(m build.Model, r *calculation.Result, g *damageGroup) {
	if g.bonus("MinionFate") == 0 {
		return
	}
	q := &minionFate{death: configured(m, "minionLifetime", math.Inf(1)), auraDelay: configured(m, "minionTravelSeconds", 0)}
	g.fate = q
	s := g.damage.Stats
	if g.bonus("LegionIgnitePct")+g.bonus("MinionBurstPct") > 0 {
		q.prepareFire(m, r, g)
	}
	if g.id == unearthGem {
		q.prepareConstructs(m, r, g)
		return
	}
	if s["SummonSeconds"] > 0 {
		s["MinionLifetime"] = min(s["MinionLifetime"], q.death)
		return
	}
	if !spiritAvailable(r, g.index) {
		return
	}
	q.persistent(p.fight, m, r, g)
}

func (q *minionFate) prepareConstructs(m build.Model, r *calculation.Result, g *damageGroup) {
	a := clientmeta.Actions(g.id)[0].Root
	level := m.Groups[g.index-1].Gems[0].Level
	q.constructs = int(a.Parts[0].Value(level, "base_number_of_skeletal_constructs_allowed"))
	q.duration = sequenceDuration(g, a.Parts[0], level)
	if q.constructs <= 0 || q.duration <= 0 {
		warn(r, g.id, "Нет лимита или времени жизни конструкций для этого уровня.")
	}
	assumption(r, g.id, "Учтены конструкции из доступных в начале боя трупов. Новые трупы не создаются. Собственные атаки конструкций в урон заклинания не входят.")
}

func (q *minionFate) prepareFire(m build.Model, r *calculation.Result, g *damageGroup) {
	mods := g.damage.Mods
	life := mods.Resolve("MinionLife", nil).Apply(configured(m, "minionLifeBase", 0), modifier.Floor)
	if life <= 0 {
		missing(r, "minionLifeBase", "Для поджога или взрыва укажите базовое здоровье одного приспешника.")
		return
	}
	resist := min(75.0, configured(m, "minionFireResist", 0)+g.bonus("LegionFireResistance")+g.bonus("MinionElementalResist"))
	self := life * g.bonus("LegionSelfBurn") / 6000 * (1 - resist/100)
	loss := max(0, self+configured(m, "minionLossPerSecond", 0)-life*g.bonus("MinionLifeRegenPct")/100)
	scale := mods.Resolve("MinionDamage", nil).Apply(life, modifier.Exact) / 100 * (1 - g.damage.Target.Resist["Fire"]/100)
	q.igniteDPS = scale * g.bonus("LegionIgnitePct")
	q.burstDamage = scale * g.bonus("MinionBurstPct")
	q.setDeath(loss, life, configured(m, "minionLowLifeAt", 0))
	key := fmt.Sprintf("Group%d", g.index)
	r.Stats[key+"MinionMaximumLife"] = life
	r.Stats[key+"LegionSelfDPS"] = self
	r.Stats[key+"LegionRadius"] = g.bonus("LegionRadius")
	assumption(r, key+".fire", "Поджог от нескольких приспешников не складывается. Цель в радиусе с момента подхода. Урон по приспешнику непрерывен, взрыв требует достижения 35% здоровья до гибели.")
}

func (q *minionFate) setDeath(loss, life, lowAt float64) {
	if loss > 0 {
		q.death = min(q.death, life/loss)
		if lowAt <= 0 {
			lowAt = .65 * life / loss
		}
	}
	if lowAt > 0 && lowAt <= q.death && q.burstDamage > 0 {
		q.burstAt = lowAt
		q.death = lowAt
	}
}

func (q *minionFate) wave(at, duration, count, seconds float64) {
	if count <= 0 {
		return
	}
	end := min(at+duration, seconds)
	if q.burstAt > 0 && at+q.burstAt <= end+timeEpsilon {
		q.explosions += count
	}
	if q.igniteDPS > 0 && end > at+q.auraDelay {
		q.fire.apply(at+q.auraDelay, end-at-q.auraDelay, seconds)
	}
}

func (f *fight) raiseConstructs(g *damageGroup) {
	q := g.fate
	if q == nil || q.constructs <= 0 || f.gems.availableCorpses() <= 0 {
		return
	}
	n := min(q.constructs, f.gems.availableCorpses())
	f.spendCorpses(n)
	f.gems.add("UnearthConstructs", float64(n))
	q.wave(f.now, min(q.duration, q.death), float64(n), f.seconds)
}

type manaReturn struct{ start, end, rate float64 }

func (q *minionFate) persistent(f *fight, m build.Model, r *calculation.Result, g *damageGroup) {
	s := g.damage.Stats
	key := fmt.Sprintf("Group%d", g.index)
	if !math.IsInf(q.death, 1) {
		extra := g.bonus("LastGaspMS") / 1000
		if q.burstAt > 0 {
			extra = 0
		}
		s["MinionLifetime"] = q.death + extra
		s["MinionUndyingStart"] = q.death
		if extra > 0 {
			r.Stats[key+"LastGaspSeconds"] = max(0, min(extra, f.seconds-q.death))
		}
		if extra > 0 && g.bonus("LastGaspSoulEater") > 0 {
			assumption(r, key+".gasp", "В последнем рывке действует прирост скорости. Для Пожирателя душ предполагается отсутствие новых убийств.")
		}
	}
	q.wave(0, g.aliveUntil(f.seconds), s["MinionCount"], f.seconds)
	if s["MinionLifetime"] <= 0 || s["MinionLifetime"] > f.seconds {
		return
	}
	q.onDeath(f, m, r, g, s["MinionLifetime"], key)
}

func (q *minionFate) onDeath(f *fight, m build.Model, r *calculation.Result, g *damageGroup, at float64, key string) {
	n := g.damage.Stats["MinionCount"]
	if share := g.bonus("MinionDeathManaPct"); share > 0 {
		amount := n * r.Stats["Mana"] * share / 100
		duration := rules.Number("recoup_duration", r.Modifiers.Resolve("RecoupSpeed", nil).Increased)
		f.gems.manaReturns = append(f.gems.manaReturns, manaReturn{at, at + duration, amount / duration})
		r.Stats[key+"MinionDeathMana"] = amount
	}
	if heal := g.bonus("DeathmarchHealPct"); heal > 0 {
		missingLife := configured(m, "alliedMinionMissingLife", 0)
		life := configured(m, "alliedMinionLife", 0)
		allies := configured(m, "alliedMinionsInRange", 0)
		r.Stats[key+"DeathmarchRestored"] = allies * min(missingLife, life*n*heal/100)
		r.Stats[key+"DeathmarchCleansed"] = allies
		r.Stats[key+"DeathmarchRadius"] = g.bonus("DeathmarchRadius")
	}
}

func (t *gemTimeline) returnMana(f *fight, from, to float64) {
	for _, v := range t.manaReturns {
		span := min(v.end, to) - max(v.start, from)
		if span <= 0 {
			continue
		}
		before := f.mana.current
		f.mana.restore(span * v.rate)
		t.add("MinionDeathManaRestored", f.mana.current-before)
		f.air.crossing(before, f.mana.current, to)
	}
}

func (g *damageGroup) addFateDamage(s map[string]float64, p *native.Contribution) {
	q, seconds := g.fate, s["RotationSeconds"]
	if q == nil || seconds <= 0 {
		return
	}
	key := fmt.Sprintf("Group%d", g.index)
	if q.fire.seconds > 0 {
		dps := q.igniteDPS * q.fire.seconds / seconds
		s[key+"LegionActiveSeconds"] = q.fire.seconds
		s[key+"LegionIgniteDPS"] = dps
		p.Ignite = max(p.Ignite, dps)
	}
	if q.explosions > 0 {
		dps := q.explosions * q.burstDamage / seconds
		s[key+"MinionExplosions"] = q.explosions
		s[key+"MinionExplosionDPS"] = dps
		p.Parts.Add("Fire", dps)
		p.Hits += dps
	}
}

func (g *damageGroup) lastGaspBonus(from, to float64) float64 {
	start := g.damage.Stats["MinionUndyingStart"]
	if start <= 0 || to <= start {
		return 0
	}
	return (to - max(start, from)) * g.bonus("LastGaspSpeed") / 100
}
func (g *damageGroup) ordinaryDamage() float64 {
	return g.damage.Mods.Resolve("MinionOrdinaryDamage", nil).Apply(1, modifier.Exact)
}
