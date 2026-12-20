package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func flashStats(m build.Model, r *calculation.Result, p clientmeta.Part, source string) bool {
	stun := p.Stats["active_skill_hit_damage_stun_multiplier_+%_final"]
	chance := p.Stats["attacks_chance_to_blind_on_hit_%"]
	if stun <= 0 || chance <= 0 {
		return false
	}
	r.Modifiers.Add("StunBuildup", modifier.More, stun, source)
	prepareBlind(m, r, chance, source)
	return true
}

func prepareBlind(m build.Model, r *calculation.Result, chance float64, source string) {
	chance, ms, pct := blindStats(m, r.Modifiers, chance)
	if chance <= 0 {
		return
	}
	r.Stats["FlashChance"], r.Stats["FlashBlindMS"], r.Stats["FlashBlindPct"] = chance, ms, pct
	assumption(r, source+".blind", "Ослепление уменьшает уклонение цели после попадания. Для дробной вероятности накапливаются ожидаемые попадания. Постоянная защита показана без временного ослепления.")
}

func sulphiteStats(m build.Model, r *calculation.Result, g build.Gem, p clientmeta.Part, source string) bool {
	const prefix = "sulphite_grenade_spire_mined_buff_"
	pct := p.Stats[prefix+"non_skill_base_all_damage_%_to_gain_as_lightning"]
	if pct <= 0 || !electricBuildup(r, g, p, source) {
		return false
	}
	if m.Config["outsideSulphite"].Value == "true" {
		return true
	}
	s := r.Stats
	s["SulphiteLightningPct"] = pct
	s["SulphiteMovementPct"] = p.Stats[prefix+"base_movement_velocity_+%"]
	s["SulphiteResistancePct"] = p.Stats[prefix+"base_resist_all_elements_%"]
	assumption(r, source+".sulphite", "Персонаж попадает в область взрыва. Бонус к урону действует со следующего удара в течение 6 секунд. Временные прибавки к сопротивлениям и скорости движения показаны отдельно.")
	return true
}

// Усиление даёт сам взрыв, ослепление требует попадания по противнику.
func (f *fight) grenadeBuffs(g *damageGroup) {
	if g.grenade == nil {
		return
	}
	s := g.damage.Stats
	f.gains.sulphite.start(f.now, f.seconds, 6000, s["SulphiteLightningPct"])
	if chance := s["FlashChance"]; chance > 0 && g.flashHits.take(g.damage.ExpectedHits()*chance/100) > 0 {
		f.gains.blind.start(f.now, f.seconds, s["FlashBlindMS"], s["FlashBlindPct"])
	}
}

func prepareFlash(r *calculation.Result, e native.Encounter, m build.Model) {
	s := r.Stats
	if s["AttackDamagePct"] <= 0 || s["HitChance"] >= 100 || e.HitChance != nil || e.Conditions["enemyBlinded"] {
		return
	}
	for _, group := range m.Groups {
		if !group.Enabled || len(group.Gems) == 0 || !group.Gems[0].Enabled {
			continue
		}
		if a, ok := clientmeta.Grenade(group.Gems[0].ID); ok && a.ID == "FlashGrenadePlayer" || redirection(group.Gems[0].ID) || grantsBlind(group.Gems[0].ID) {
			s["FlashTargetEvasion"] = s["EnemyEvasion"]
			return
		}
	}
}

func (f *fight) afterFlash(g *damageGroup) {
	pct := f.gains.blind.at(f.now)
	if f.gems.night.engulf.until > f.now {
		pct = max(20, pct)
	}
	s := g.damage.Stats
	chance := s["HitChance"]
	if pct > 0 && s["FlashTargetEvasion"] > 0 {
		chance = rules.Number("player_hit_chance", s["EffectiveAccuracy"], s["FlashTargetEvasion"]*(1-pct/100))
	}
	if s["EstimatedHitChance"] > 0 && s["AttackDamagePct"] > 0 && chance < 100 {
		chance = f.maimedChance(s, pct, chance)
	}
	if chance <= s["HitChance"] {
		return
	}
	g.support.extraHits += (chance - s["HitChance"]) * max(1, g.damage.Target.HitsPerUse) / 100
	g.damage.Stats = maps.Clone(s)
	g.damage.Stats["HitChance"] = chance
}

func blindStats(m build.Model, mods modifier.List, chance float64) (float64, float64, float64) {
	if m.Config["enemyBlinded"].Value != "" || mods.Resolve("CannotBlind", nil).Known {
		return 0, 0, 0
	}
	pct := min(100, mods.Resolve("BlindEffect", nil).Apply(clientmeta.Combat().BlindPct, modifier.Exact))
	// Базовая длительность из KeywordPopups клиента GGG.
	return chance, mods.Resolve("BlindDuration", nil).Apply(4000, modifier.Exact), pct
}
