package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	pactAction     = "PyromanticPactPlayer"
	tempestAction  = "ManaTempestPlayer"
	batteryAction  = "EternalManaTempestPlayer"
	sealAction     = "UnleashPlayer"
	voltaicAction  = "VoltaicMarkPlayer"
	exchangeAction = "AnimusExchangePlayer"
)

type spellBonus struct {
	dark                                         float64
	lightning, fire, mantra, penalty, echoFactor float64
	echoes, areas                                int
}
type spellEffects struct {
	storm          manaStorm
	stay, overflow float64
	seals          *damageGroup
	sealEnd        float64
	mark           *damageGroup
	markEnd        float64
	voltaic        buffWindow
}

func spellAura(m build.Model, r *calculation.Result, a clientmeta.Action, g build.Gem, value func(string) float64, source string) {
	s := r.Stats
	if a.ID == pactAction {
		s["PactManaPct"] = value("pyromantic_pact_max_mana_permyriad_to_add_to_non_channelled_spell_mana_cost") / 100
		s["PactFirePct"] = value("pyromantic_pact_all_damage_%_to_gain_as_fire_to_grant_to_non_channelling_spells_per_100_current_mana")
		assumption(r, source, "Пакт проверяет полные сотни маны и порог 65% до оплаты чар без поддержания.")
		return
	}
	if m.Config["manaFlaskUsed"].Value == "true" {
		stormStats(s, a, g)
		s["TempestFlask"] = 1
	}
	assumption(r, source, "Флакон маны задаёт одно применение в начале боя. Разделение снаряда не даёт повторного попадания по той же цели.")
}

func spellParameters(r *calculation.Result, a clientmeta.Action, g build.Gem) {
	s := r.Stats
	switch a.ID {
	case eclipseAction:
		r.Modifiers.Add("SupportGlory", modifier.Base, a.Parts[0].Value(g.Level, "active_skill_requires_X_glory"), a.ID)
		s["EclipseKeepChance"] = a.QualityBonus(g.Quality, "chance_to_retain_40%_of_glory_on_use_%")
	case refutationAction:
		s["RefutationQuality"] = a.QualityBonus(g.Quality, "runic_fortress_stun_threshold_+%_final")
		s["RefutationMinimum"] = a.Timing(g.Level).Cost["Ward"]
	case mantraAction:
		s["MantraComboQuality"] = a.QualityBonus(g.Quality, "active_skill_required_number_of_combo_stacks")
	case triskelionAction:
		s["TriskelionQuality"] = a.QualityBonus(g.Quality, "triskelion_cascade_next_skill_damage_+%_final")
		s["WardCost"] = max(s["WardCost"], a.Timing(g.Level).Cost["Ward"])
	case selfSacrificeAction:
		s["SacrificeRecoveryQuality"] = a.QualityBonus(g.Quality, "self_sacrifice_recover_%_of_sacrificed_life_as_energy_shield")
	case tempestAction:
		stormStats(s, a, g)
	case jadeAction:
		s["JadeGuardQuality"] = a.QualityBonus(g.Quality, "maximum_life_%_damage_absorbed_per_jade_consumed")
	case voltaicAction:
		s["VoltageQuality"] = a.QualityBonus(g.Quality, "thaumaturgist_mark_hit_damage_electrocute_multiplier_+%")
		s["VoltageExtra"] = a.Parts[0].Value(g.Level, "thaumaturgist_mark_damage_buff_damage_%_to_gain_as_lightning") + a.QualityBonus(g.Quality, "thaumaturgist_mark_damage_buff_damage_%_to_gain_as_lightning")
	}
}

// До оплаты сохраняем запас для обоих эффектов пакта. Рост постоянной
// потери от бури зависит уже от фактически списанной стоимости.
func (f *fight) pact(g *damageGroup, before float64) float64 {
	s := f.gems.stats
	if s["PactManaPct"] <= 0 || g.minion || !clientmeta.IsSpell(g.id) || clientmeta.HasTag(g.id, "Channel") || clientmeta.HasTag(g.id, "Channelling") {
		return 0
	}
	if before >= .65*s["Mana"] {
		return 2
	}
	return 1
}

func (f *fight) spellPrice(g *damageGroup) float64 {
	s := g.damage.Stats
	multi := f.pact(g, f.mana.current)
	if multi == 0 || g.damage.Mods.Resolve("NoManaCost", nil).Known {
		return s["ManaCost"]
	}
	extra := multi * f.gems.stats["PactManaPct"] * f.gems.stats["Mana"] / 100
	if _, ok := s["BaseManaCost"]; !ok {
		return s["ManaCost"] + math.Floor(extra)
	}
	v := calculation.Result{Stats: map[string]float64{"BaseManaCost": s["BaseManaCost"] + extra, "ArchmageCost": s["ArchmageCost"], "ManaCost": s["ManaCost"] + extra}, Modifiers: g.damage.Mods}
	finalSkillCosts(&v)
	return math.Floor(v.Stats["ManaCost"])
}

func (f *fight) spellPaid(g *damageGroup, before, cost float64) {
	s := f.gems.stats
	g.magic = spellBonus{}
	if n := f.pact(g, before); n > 0 {
		g.magic.fire = math.Floor(before/100) * s["PactFirePct"] * n
		f.gems.add("PactCasts", 1)
		f.gems.add("PactExtraSpent", max(0, cost-g.damage.Stats["ManaCost"]))
		s["PactPeakFirePct"] = max(s["PactPeakFirePct"], g.magic.fire)
	}
	storm := &f.gems.magic.storm
	if cost <= 0 || storm.bonusEnd <= f.now || g.minion || !clientmeta.IsSpell(g.id) {
		return
	}
	g.magic.lightning = storm.gain
	f.gems.add("TempestCasts", 1)
	if f.now < storm.end {
		storm.drain += cost * storm.share
		if f.mana.current <= timeEpsilon {
			storm.close(f.now)
		}
	}
}

func (f *fight) castMagic(g *damageGroup) bool {
	a, m := g.rite, &f.gems.magic
	switch a.id {
	case tempestAction:
		m.storm.open(g.damage.Stats, f.now, m.stay)
		g.ready = max(g.ready, m.storm.bonusEnd)
	case sealAction:
		m.seals = g
		m.sealEnd = f.now + a.value("base_osm_duration")/1000
		g.ready = max(g.ready, m.sealEnd)
	case voltaicAction:
		m.mark = g
		m.voltaic = buffWindow{}
		m.markEnd = f.now + a.value("base_skill_effect_duration")/1000
		g.ready = max(g.ready, m.markEnd)
	case exchangeAction:
		f.exchangeWard(a)
	default:
		return false
	}
	return true
}

func (f *fight) exchangeWard(a *gemRite) {
	ward := f.chainState.pool(f)
	limit := f.gems.stats["MaxRunicWard"] * (1 + f.gems.magic.overflow/100)
	amount := min(max(0, f.life.current), a.value("animus_exchange_spend_up_to_X_life"))
	gain := min(max(0, limit-*ward), amount*a.value("animus_exchange_gain_%_maximum_life_spent_as_ward")/100)
	f.life.spend(amount)
	*ward += gain
	f.gems.add("AnimusLifeSpent", amount)
	f.gems.add("AnimusWardRecovered", gain)
}

func (f *fight) unseal(g *damageGroup, cast float64) int {
	m := &f.gems.magic
	if m.seals == nil || f.now >= m.sealEnd || g.damage.Stats["Cooldown"] > 0 || g.automatic || g.minion {
		return 0
	}
	if !clientmeta.IsSpell(g.id) || !clientmeta.HasTag(g.id, "Multicastable") {
		return 0
	}
	a := m.seals.rite
	repeats := a.value("staff_unleash_number_of_seals_for_next_skill")
	cooldown := cast * a.value("staff_unleash_cooldown_%_of_cast_time") / 100
	cooldown /= max(.01, m.seals.damage.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact))
	m.seals.ready = f.now + cooldown
	m.seals = nil
	f.gems.add("EmpoweredRepeats", repeats)
	f.gems.stats["EmpowerCooldown"] = cooldown
	return int(repeats)
}

func (f *fight) markBuildup() float64 {
	m := &f.gems.magic
	if m.mark == nil || f.now >= m.markEnd {
		return 1
	}
	return 1 + (m.mark.rite.value("thaumaturgist_mark_hit_damage_electrocute_multiplier_+%")+m.mark.damage.Stats["VoltageQuality"])/100
}

func (f *fight) popVoltage() {
	m := &f.gems.magic
	if m.mark == nil || f.now >= m.markEnd {
		return
	}
	g := m.mark
	m.voltaic.start(f.now, f.seconds, g.rite.value("base_secondary_skill_effect_duration"), g.damage.Stats["VoltageExtra"])
	g.ready = m.voltaic.end
	f.gems.add("VoltageActivations", 1)
	f.gems.add("VoltageSeconds", m.voltaic.end-f.now)
	m.mark = nil
}

// Эти прибавки читаются при создании эффекта в ротации.
func spellEffectQuality(id string) bool {
	switch id {
	case jadeAction, voltaicAction, tempestAction, batteryAction, avatarAction, trinityAction, pactAction:
		return true
	}
	return false
}
