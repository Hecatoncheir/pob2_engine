package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/rules"

type formulaDetail struct {
	Stat   string       `json:"stat"`
	Inputs rules.Values `json:"inputs"`
	Steps  []rules.Step `json:"steps"`
}

type formulaReport struct {
	stats   rules.Values
	details []formulaDetail
}

// В отчёт попадают только воспроизводимые результаты с полным набором входов.
func (f *formulaReport) add(stat, id string, keys map[string]string) {
	result, ok := f.stats[stat]
	if !ok {
		return
	}
	inputs := rules.Values{}
	for name, key := range keys {
		v, found := f.stats[key]
		if !found {
			return
		}
		inputs[name] = v
	}
	values, steps, err := rules.Active().Explain(id, inputs)
	if err == nil && values[id] == result {
		f.details = append(f.details, formulaDetail{stat, inputs, steps})
	}
}

func formulaDetails(stats rules.Values) []formulaDetail {
	f := formulaReport{stats: stats, details: []formulaDetail{}}
	f.add("BoltReloadSeconds", "bolt_reload", map[string]string{"seconds": "BoltReloadBase", "speed": "BoltReloadSpeed", "modifier": "BoltReloadModifier"})
	f.add("ShotsPerLoad", "shots_per_load", map[string]string{"bolts": "BoltCount", "chance": "AmmoSaveChance"})
	f.add("Speed", "bolt_rate", map[string]string{"bolts": "ShotsPerLoad", "firing": "BoltFiringRate", "reload": "BoltReloadSeconds"})
	f.add("SkillPartDPS", "part_dps", map[string]string{"hits": "PartHitDPS", "dot": "PartDotDPS", "ailments": "PartAilmentDPS"})
	f.add("EstimatedHitChance", "player_hit_chance", map[string]string{"accuracy": "EffectiveAccuracy", "evasion": "EnemyEvasion"})
	f.add("CritChance", "confirmed_crit", map[string]string{"base": "BaseAttackCritChance", "hit_chance": "HitChance"})
	// Бои с печатями молнии усредняются отдельно в симуляторе.
	if stats["StormTrials"] == 0 {
		f.add("FullDPS", "FullDPS", map[string]string{"hits": "FullHitDPS", "dot": "FullDotDPS", "ailments": "FullAilmentDPS"})
		f.add("EstimatedKillSeconds", "kill_time", map[string]string{"pool": "EnemyHitPool", "dps": "FullDPS"})
	}
	for _, key := range []string{"Life", "Mana", "Spirit"} {
		f.add(key+"Unreserved", "available", map[string]string{"pool": key, "reserved": key + "Reserved"})
	}
	f.add("EffectiveAccuracy", "accuracy_at_range", map[string]string{"accuracy": "Accuracy", "penalty": "AccuracyPenaltyPct"})
	for _, key := range []string{"FireResist", "ColdResist", "LightningResist", "ChaosResist"} {
		f.add(key+"Uncapped", "resistance_raw", map[string]string{"total": key + "Total", "penalty": key + "Penalty"})
		f.add(key, "capped", map[string]string{"amount": key + "Uncapped", "limit": key + "Max"})
	}
	return f.details
}
