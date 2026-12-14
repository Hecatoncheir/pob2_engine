package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"math"
)

func passiveStats(r *calculation.Result) {
	s := r.Stats
	for _, key := range []string{"LifeOnKillPct", "ManaGainKillPct", "MeleeRange", "AdditionalProjectiles"} {
		if value := r.Modifiers.Resolve(key, nil); value.Known {
			s[key] = value.Base
		}
	}
	for _, key := range []string{"PierceChance", "TerrainChainChance", "SaveFlaskCharge"} {
		if value := r.Modifiers.Resolve(key, nil); value.Known {
			s[key] = min(100, max(0, value.Base))
		}
	}
	for _, key := range []string{"MovingSkillPenalty", "IncomingCritBonus", "TerrainArrowChance", "PinBuildup"} {
		if value := r.Modifiers.Resolve(key, nil); value.Known {
			s[key+"Pct"] = value.Apply(100, modifier.Exact) - 100
		}
	}
	if v := r.Modifiers.Resolve("ElementalAilmentThreshold", nil); v.Known {
		s["ElementalAilmentThreshold"] = v.Apply(s["AilmentThreshold"], modifier.Floor)
	}
	if s["LifeOnKillPct"] > 0 {
		s["LifeOnKill"] = math.Floor(s["Life"] * s["LifeOnKillPct"] / 100)
	}
	if s["ManaGainKillPct"] > 0 {
		s["ManaOnKill"] = math.Floor(s["Mana"] * s["ManaGainKillPct"] / 100)
	}
	if s["AdditionalProjectiles"] > 0 && s["BoltProjectiles"] > 0 {
		s["BoltProjectiles"] += s["AdditionalProjectiles"]
	}
	recoupStats(r)
}

func recoupStats(r *calculation.Result) {
	s := r.Stats
	active := false
	for _, key := range []string{"LifeRecoup", "ManaRecoup", "EnergyShieldRecoup", "PhysicalLifeRecoup", "ElementalLifeRecoup", "ElementalEnergyShieldRecoup"} {
		if pct := r.Modifiers.Resolve(key, nil).Base; pct > 0 {
			s[key+"Pct"] = pct
			active = true
		}
	}
	speed := r.Modifiers.Resolve("RecoupSpeed", nil).Increased
	if active || speed > 0 {
		s["RecoupSeconds"] = rules.Number("recoup_duration", speed)
	}
}

// После переноса и снижения урона каждая часть возвращается независимо.
// Урон щиту тоже входит в полученный удар. Переданная тени часть исключена.
func (p *defenceSeries) recoupHit(s map[string]float64, hit float64) {
	duration := s["RecoupSeconds"]
	if duration <= 0 || s["EstimatedHitTaken"] <= 0 {
		return
	}
	scale := hit / s["EstimatedHitTaken"]
	physical := s["EstimatedPhysicalHitTaken"] * scale
	elemental := (s["EstimatedFireHitTaken"] + s["EstimatedColdHitTaken"] + s["EstimatedLightningHitTaken"]) * scale
	for _, key := range []string{"Life", "Mana", "EnergyShield"} {
		amount := hit*s[key+"RecoupPct"] + physical*s["Physical"+key+"RecoupPct"] + elemental*s["Elemental"+key+"RecoupPct"]
		if amount > 0 {
			p.recoup = append(p.recoup, recoupWindow{p.at + duration, amount / (100 * duration), key})
		}
	}
}

func (p *defenceSeries) restoreWindow(s map[string]float64, w recoupWindow, elapsed float64) {
	current, maximum := &p.life, s["LifeUnreserved"]
	switch w.pool {
	case "Mana":
		current, maximum = &p.mana, s["ManaUnreserved"]
	case "EnergyShield":
		current, maximum = &p.shield, s["EnergyShield"]
	}
	actual := min(elapsed*w.rate, max(0, maximum-*current))
	*current += actual
	s[w.pool+"Recouped"] += actual
}
