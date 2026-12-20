package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func (p *fightingPet) prepareLife(m build.Model, r *calculation.Result, g *damageGroup) {
	key := fmt.Sprintf("Group%d", g.index)
	life := configured(m, "baseCompanionLife", configured(m, "minionLifeBase", 0))
	life = g.damage.Mods.Resolve("MinionLife", nil).Apply(life, modifier.Floor)
	life = g.damage.Mods.Resolve("CompanionLife", nil).Apply(life, modifier.Floor)
	r.Stats[key+"CompanionMaximumLife"] = life
	p.life = configured(m, "companionLife", life)
	if life > 0 {
		p.life = min(p.life, life)
	}
	p.uptime = math.Inf(1)
	if g.damage.Stats["ManifestWeapon"] == 0 {
		p.uptime = configured(m, "minionLifetime", p.uptime)
		if p.life <= 0 && g.bonus("LoyaltyIntercept") > 0 {
			missing(r, key+".companion", "Для переноса урона укажите запас здоровья спутника.")
		}
	}
	p.catha(m, r, g, key, life)
}
func (p *fightingPet) catha(m build.Model, r *calculation.Result, g *damageGroup, key string, life float64) {
	if g.bonus("CathaBlindRadius") <= 0 {
		return
	}
	distance := configured(m, "companionDistance", 0)
	if distance*10 <= g.bonus("CathaBlindRadius") {
		p.blind = 1
	}
	r.Stats[key+"CathaBlind"] = p.blind
	if distance*10 > g.bonus("CathaIgniteRadius") {
		return
	}
	if life <= 0 {
		missing(r, key+".catha", "Для поджога от спутника укажите его базовое максимальное здоровье.")
		return
	}
	scale := g.damage.Mods.Resolve("MinionDamage", nil).Apply(life, modifier.Exact)
	p.ignite = scale * g.bonus("CathaIgnite") / 100 * max(0, 1-g.damage.Target.Resist["Fire"]/100)
	assumption(r, key+".catha", "Аура действует, пока цель в радиусе спутника. Ослепление не отменяет заранее заданные успешные удары по герою.")
}

func (plan *rotationPlan) preparePets(r *calculation.Result) {
	f := plan.fight
	for _, g := range plan.groups {
		if g.pet == nil || g.rate <= 0 {
			continue
		}
		if g.pet.pack != nil {
			g.pet.pack.moon = &f.gems.moon
			g.pet.pack.predator = &f.gems.predator
			if g.pet.pack.kind == wolfPack {
				f.gems.predator.packs = append(f.gems.predator.packs, g.pet)
			}
			if g.pet.pack.kind == hyenaPack {
				f.gems.hyenas = append(f.gems.hyenas, g.pet)
			}
		}
		f.bindCompanion(r, g)
		if g.pet.hireling != nil {
			f.startHireling(g)
		}
	}
}
func (f *fight) bindCompanion(r *calculation.Result, g *damageGroup) {
	if g.damage.Stats["ManifestWeapon"] > 0 {
		return
	}
	pct := g.bonus("LoyaltyIntercept")
	if pct <= 0 || f.defence == nil {
		return
	}
	v := &f.defence.series
	if v.pet != nil {
		warn(r, "companion.intercept", "Для нескольких переносов урона на спутников учтена только первая группа.")
		return
	}
	v.pet = g.pet
	v.companion = g.pet.life
	v.loyalty = pct
	v.romira = g.bonus("LoyaltyRecoup")
}
func (p *fightingPet) interceptDeath(at float64) {
	if p.pack != nil {
		p.pack.firstDeath = at
		return
	}
	p.uptime = at
}

func (p *defenceSeries) shareWithCompanion(hit float64, s map[string]float64) float64 {
	if p.companion <= 0 || hit <= 0 {
		return hit
	}
	if p.pet != nil && p.at >= p.pet.uptime {
		return hit
	}
	pct := min(100, max(0, s["CompanionIntercept"]+p.loyalty))
	protected := p.absorbCompanion(hit * pct / 100)
	s["CompanionGuardAbsorbed"] += protected
	diverted := min(p.companion, hit*pct/100-protected)
	p.companion -= diverted
	s["CompanionDamageTaken"] += diverted
	if p.pet != nil && p.companion <= 0 {
		p.pet.interceptDeath(p.at)
		s["CompanionDeathSeconds"] = p.at
	}
	if p.romira > 0 && diverted > 0 {
		amount := diverted * min(1, p.loyalty/pct) * p.romira / 100
		duration := s["RecoupSeconds"]
		if duration <= 0 {
			duration = rules.Number("recoup_duration", 0)
		}
		p.conditionalRecoup(s, duration, amount, "Life")
		s["RomiraRecoupCreated"] += amount
	}
	return hit - diverted - protected
}

func (p *defenceSeries) absorbCompanion(hit float64) float64 {
	if p.pet == nil || p.pet.hireling == nil {
		return 0
	}
	h := p.pet.hireling
	if p.at >= h.guardEnd {
		return 0
	}
	blocked := min(h.guard, hit)
	h.guard -= blocked
	return blocked
}
