package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Эти поддержки действуют только на своё проклятие. Время предварительного
// сотворения и оплата до начала боя не входят в полосу ресурсов ротации.
func utilityEvent(m build.Model, r *calculation.Result, local *modifier.List, action string, gem build.Gem, source string) bool {
	chains := clientmeta.Actions(gem.ID)
	if len(chains) != 1 || chains[0].Unused || len(chains[0].Root.Parts) != 1 {
		return false
	}
	c := chains[0]
	if action == "ShroudPlayer" {
		return shroudEvent(m, r, c, gem.Level, source)
	}
	if _, ok := curseFields[action]; !ok {
		return false
	}
	v := gemRite{id: c.Root.ID, part: c.Root.Parts[0], level: gem.Level}
	switch v.id {
	case "SupportHexBloomPlayer":
		local.Add("HexSpread", modifier.Base, v.value("transfer_hexes_to_X_nearby_enemies_on_kill"), source)
	case "SupportAbidingHexPlayer":
		if m.Config["chargedCurse"].Value == "true" {
			local.Add("CurseDuration", modifier.More, v.value("support_consume_power_charge_to_gain_curse_duration_+%_final"), source)
			r.Stats[action+"PowerSpent"] = 1
		} else {
			diagnostic(r, "info", source, "Для продления проклятия укажите расход заряда энергии до начала боя.")
		}
	case "SupportKalisasCrescendoPlayer":
		local.Add("PacifiedPct", modifier.Base, v.value("curse_pacify_for_final_%_of_duration"), source)
		r.Stats[action+"PacifyImmunity"] = v.value("apply_unaffected_by_pacifying_curses_for_x_ms_on_curse_expiry") / 1000
	case "SupportCursedGroundPlayer":
		curseZone(r, action, v, source)
	default:
		return linkedHex(r, local, c, action, v, source)
	}
	return true
}

func curseZone(r *calculation.Result, action string, v gemRite, source string) {
	r.Stats[action+"ZoneLimit"] = v.value("maximum_curse_zones_allowed")
	assumption(r, source, "Цель находится в одной области проклятия. Перекрывающиеся области не умножают урон.")
}

func linkedHex(r *calculation.Result, local *modifier.List, c clientmeta.Chain, action string, v gemRite, source string) bool {
	if len(c.Linked) != 1 || len(c.Linked[0].Parts) != 1 {
		return false
	}
	switch v.id {
	case "SupportImpendingDoomTwoPlayer":
		local.Add("CurseDuration", modifier.More, v.value("support_impending_doom_curse_duration_+%_final"), source)
	case "SupportDoedresUndoingPlayer", "SupportHayoxisBindingPlayer":
		curseZone(r, action, v, source)
		r.Stats[action+"ZoneCooldown"] = float64(c.Root.Cooldown[v.level][1]) / 1000
	case "SupportDecayingHexPlayer", "SupportWastingHexPlayer", "ViciousHexSupportPlayer":
	default:
		return false
	}
	r.Stats[action+v.id] = float64(v.level)
	return true
}

func curseWindows(m build.Model, s map[string]float64, id string, local modifier.List) {
	duration := s[id+"Duration"]
	if pct := local.Resolve("PacifiedPct", nil).Base; pct > 0 {
		s[id+"PacifyDuration"] = duration * pct / 100
		s[id+"PacifyStart"] = duration - s[id+"PacifyDuration"]
	}
	if spread := local.Resolve("HexSpread", nil).Base; spread > 0 {
		s[id+"SpreadPerKill"] = min(spread, configured(m, "nearbyEnemies", 0))
	}
}

func (p *rotationPlan) collectHex(m build.Model, r *calculation.Result, target native.Target, index int, root clientmeta.Action) {
	group := m.Groups[index-1]
	if r.Stats[root.ID+"Active"] == 0 || group.ExcludeFromDPS {
		return
	}
	if p.hexes == nil {
		p.hexes = make(map[string]bool)
	}
	for _, gem := range group.Gems[1:] {
		c, ok := hexChain(gem)
		if !ok {
			continue
		}
		key := root.ID + c.Root.ID
		if r.Stats[key] == 0 || p.hexes[key] {
			continue
		}
		p.hexes[key] = true
		h := hexEvent{key: key, action: c.Linked[0], level: equippedSpellLevel(group.Gems[0], r.Modifiers), duration: r.Stats[root.ID+"Duration"], seconds: p.fight.seconds, root: gemRite{id: c.Root.ID, part: c.Root.Parts[0], level: int(r.Stats[key])}}
		h.schedule(p, m, r, target, index)
	}
}

func hexChain(gem build.Gem) (clientmeta.Chain, bool) {
	if gem.Enabled {
		chains := clientmeta.Actions(gem.ID)
		if len(chains) == 1 && len(chains[0].Linked) == 1 && len(chains[0].Root.Parts) == 1 {
			return chains[0], true
		}
	}
	return clientmeta.Chain{}, false
}

type hexEvent struct {
	key               string
	root              gemRite
	action            clientmeta.Action
	level             int
	duration, seconds float64
}

func (h hexEvent) schedule(plan *rotationPlan, m build.Model, r *calculation.Result, t native.Target, index int) {
	d := native.SkillDamage{Target: t, Mods: utilityModifiers(r), Stats: map[string]float64{}}
	g := &damageGroup{index: index, id: h.action.ID, damage: d, automatic: true}
	if h.root.id == "SupportDecayingHexPlayer" || h.root.id == "SupportWastingHexPlayer" {
		h.debuff(g, r)
	} else {
		h.blast(g, m, r)
	}
	if g.dot != nil || g.strikes > 0 {
		plan.groups = append(plan.groups, g)
	}
}

func (h hexEvent) debuff(g *damageGroup, r *calculation.Result) {
	p := h.action.Parts[0]
	duration := g.damage.Mods.Resolve("SkillDuration", nil).Apply(p.Value(h.level, "base_skill_effect_duration")/1000, modifier.Exact)
	decay := p.Value(h.level, "base_decay_to_inflict_per_minute") / 60
	dot := p.Value(h.level, "base_chaos_damage_to_deal_per_minute") / 60
	if decay+dot <= 0 || duration <= 0 {
		warn(r, h.key, "Нет параметров порчи на уровне проклятия.")
		return
	}
	g.dot = &dotWindow{end: duration, seconds: min(h.seconds, duration), decay: decay}
	g.damage.DotType = "Chaos"
	g.damage.Stats["DotDPS"] = g.damage.Mods.Resolve("Damage", modifier.Scope{"chaos": true, "dot": true}).Apply(dot, modifier.Exact)
	r.Stats[h.key+"Seconds"] = g.dot.seconds
	assumption(r, h.key, "Порча срабатывает один раз в начале боя. Распад учитывается отдельно от постепенного урона хаосом.")
}

func (h hexEvent) blast(g *damageGroup, m build.Model, r *calculation.Result) {
	element := "Chaos"
	if h.root.id == "SupportHayoxisBindingPlayer" {
		element = "Physical"
	}
	p := h.action.Parts[0]
	suffix := "_base_" + strings.ToLower(element) + "_damage"
	base := (p.Value(h.level, "spell_minimum"+suffix) + p.Value(h.level, "spell_maximum"+suffix)) / 2
	if base <= 0 {
		warn(r, h.key, "Нет урона срабатывания на уровне проклятия.")
		return
	}
	g.damage = triggeredDamage(g.damage, p, h.level, base, element, h.action.Kind)
	g.strikes = h.hits(m, r)
	g.uses = g.strikes
	g.weight = g.strikes
	r.Stats[h.key+"Hits"] = g.strikes
	r.Stats[h.key+"Average"] = g.damage.Stats["AverageDamage"]
}

func (h hexEvent) hits(m build.Model, r *calculation.Result) float64 {
	v := h.root.value
	switch h.root.id {
	case "SupportHayoxisBindingPlayer":
		delay := v("trigger_from_hayhoxis_binding_after_x_ms") / 1000
		if delay > h.duration {
			return 0
		}
		a := h.action.Parts[0]
		count := a.Value(h.level, "annihilation_hit_intervals")
		length := a.Value(h.level, "annihilation_blast_duration_ms") / 1000
		assumption(r, h.key, "После накопления силы цель остаётся в зоне. Попадания распределены по длительности взрыва с первым ударом в начале.")
		return timedCount(h.seconds-delay, length, count)
	case "SupportDoedresUndoingPlayer":
		interval := v("doedre_cursed_ground_toad_spawn_interval_ms") / 1000
		if interval <= 0 {
			return 0
		}
		assumption(r, h.key, "Рассчитана первая стая жаб одной зоны. Каждая жаба достигает цели сразу после появления.")
		return min(v("max_toads_per_doedre_cursed_ground"), math.Floor(min(h.seconds, h.duration)/interval))
	case "SupportImpendingDoomTwoPlayer":
		assumption(r, h.key, "Взрыв происходит после естественного окончания одного проклятия с максимальной задержкой. Досрочное снятие не задано.")
		if h.duration+v("vicious_hex_explosion_delay_ms_maximum")/1000 <= h.seconds {
			return 1
		}
	case "ViciousHexSupportPlayer":
		assumption(r, h.key, "Взрываются погибшие проклятые соседи в радиусе основной цели. Убийства происходят равномерно, восстановление применений последовательное.")
		return h.killBursts(configured(m, "cursedKillsPerSecond", 0))
	}
	return 0
}

func timedCount(available, length, count float64) float64 {
	if available < 0 || length <= 0 || count <= 0 {
		return 0
	}
	return min(count, 1+math.Floor(available*count/length+timeEpsilon))
}

func (h hexEvent) killBursts(rate float64) float64 {
	cd := h.action.Cooldown[h.level]
	if rate <= 0 || cd[0] <= 0 || cd[1] <= 0 {
		return 0
	}
	interval := float64(cd[1]) / 1000
	stock, ready, hits := cd[0], 0., 0.
	for i := 1; i <= int(h.seconds*rate); i++ {
		now := float64(i) / rate
		for stock < cd[0] && ready <= now+timeEpsilon {
			stock++
			ready += interval
		}
		if stock == 0 {
			continue
		}
		if stock == cd[0] {
			ready = now + interval
		}
		hits++
		stock--
	}
	return hits
}
