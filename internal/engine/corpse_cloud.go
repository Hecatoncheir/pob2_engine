package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const corpseCloudID = "Metadata/Items/Gems/SkillGemCorpseCloud"

func describeCorpseCloud(m build.Model, r *calculation.Result, gem build.Gem, source string) {
	chains := clientmeta.Actions(gem.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 2 {
		warn(r, source, "Нет данных об облаке и взрыве «Разложения».")
		return
	}
	q := sequence{chains[0], gem.Level, gem.Quality}
	cast := q.Root.Timing(gem.Level).Cast
	if cast <= 0 || q.root("base_skill_effect_duration") <= 0 {
		warn(r, source, "Неизвестны время сотворения или длительность облака.")
		return
	}
	q.describe(r)
	s := r.Stats
	s["Speed"] = r.Modifiers.Resolve("Speed", modifier.Scope{"spell": true}).Apply(1/cast, modifier.Exact)
	s["GasSeconds"] = effectSeconds(r.Modifiers, q.root("base_skill_effect_duration"))
	s["GasRadius"] = q.root(areaRadius) * areaScale(r.Modifiers, 0, 0) / 10
	s["CorpseCloudBaseChaos"] = configured(m, "corpseLife", 0) * q.root("corpse_explosion_monster_life_permillage_chaos") / 1000
	s["GasExplosionDelay"] = q.root("explosion_delay_ms") / 1000
	s["SequenceReady"] = 1
	if s["CorpseCloudBaseChaos"] <= 0 {
		missing(r, "corpseLife", "Для некротического яда «Разложения» укажите здоровье трупа.")
	}
	assumption(r, source+".cloud", "Один труп даёт одно облако. Цель неподвижна. Яд действует с момента, когда облако достигает цели, до подрыва или рассеивания. В перекрывающихся облаках действует сильнейший яд.")
}

func (p *rotationPlan) planCorpseCloud(m build.Model, r *calculation.Result, g *damageGroup) {
	s := g.damage.Stats
	q := sequence{clientmeta.Actions(g.id)[0], int(s["ChainLevel"]), 0}
	a := &actionSeries{kind: "corpseCloud", gated: true, sequence: q, owner: g}
	a.reactionPart(q.Root, q.Root.Parts[1])
	// Здоровье трупа задаёт базу яда. Попадание наносит только взрыв.
	d := g.damage
	d.Stats = map[string]float64{"ChaosAverage": s["CorpseCloudBaseChaos"]}
	g.gas = &gasSource{
		unconditional: true, rate: d.CloudPoison(), duration: s["GasSeconds"], radius: s["GasRadius"],
		growth:    q.root("active_skill_ground_effect_radius_+%_final_per_second") / 100,
		cap:       q.root("active_skill_ground_effect_radius_+%_final_per_second_max") / 100,
		explosion: &childAttack{hit: a.hits[0]}, delay: s["GasExplosionDelay"],
		burning: m.Config["ignitedGround"].Value == "true",
	}
	g.gas.contactDelay = g.gas.reachDelay(configured(m, "chainImpactOffset", 0))
	g.timedPoison = true
	p.registerSequence(g, a, r)
}

// Рост радиуса линейный. До соприкосновения облако существует, но не отравляет цель.
func (a *gasSource) reachDelay(distance float64) float64 {
	if distance <= a.radius {
		return 0
	}
	if a.growth <= 0 || distance > a.radius*(1+a.cap)+timeEpsilon {
		return a.duration
	}
	return max(0, (distance/a.radius-1)/a.growth)
}

func (f *fight) createCorpseCloud(g *damageGroup) {
	if f.gems.availableCorpses() < 1 || f.poison == nil {
		return
	}
	f.spendCorpses(1)
	f.gems.add("CorpseCloudsConsumedCorpses", 1)
	f.poison.advance(f.now)
	f.poison.spawnGas(g, 1, g.gas.rate, 1)
	f.startVipers(g)
	if g.gas.burning {
		f.explodeClouds()
	}
}
