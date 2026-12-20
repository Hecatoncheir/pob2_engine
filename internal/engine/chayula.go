package engine

import (
	"fmt"
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	handGem        = "Metadata/Items/Gem/SkillGemHandOfChayula"
	chayulaAction  = "HandOfChayulaPlayer"
	handCurseTime  = "base_curse_duration_+%"
	handMarkEffect = "mark_effect_+%"
)

type handEffects struct {
	hexes                            []*blockHex
	mark                             *damageGroup
	duration, cooldown, bonus, extra float64
}

func handSocket(id string) (clientmeta.Action, bool) {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || chains[0].Unused {
		return clientmeta.Action{}, false
	}
	a := chains[0].Root
	return a, len(a.Parts) > 0 && (a.Kind == "curse" || a.Has("Mark"))
}

func (p *rotationPlan) prepareHand(m build.Model, r *calculation.Result, g *damageGroup) *handEffects {
	if g.id != handGem {
		return nil
	}
	gems := m.Groups[g.index-1].Gems
	q := g.socketSequence(gems[0])
	hand := &handEffects{}
	for i, gem := range gems[1:] {
		a, ok := handSocket(gem.ID)
		if !gem.Enabled || !ok {
			continue
		}
		gem.Level = equippedSpellLevel(gem, r.Modifiers)
		source := gemSource(g.index, i+2, gem)
		if a.Kind == "curse" {
			p.addHandHex(m, r, hand, gem, a, q.child(handCurseTime), source)
		} else {
			hand.addMark(r, gem, a, q.child(handMarkEffect), g.index, source)
		}
	}
	if hand.mark == nil && len(hand.hexes) == 0 {
		missing(r, gemSource(g.index, 1, gems[0]), "Для применения метки или проклятия вложите в «Длань Чаюлы» подходящий камень. Сам удар рассчитан.")
		return nil
	}
	assumption(r, "hand.hit", "Проклятие применяется при контакте без отдельного сотворения. Метка оплачивается при срабатывании. Оба эффекта влияют на последующие попадания по той же цели.")
	return hand
}

func (p *rotationPlan) addHandHex(m build.Model, r *calculation.Result, h *handEffects, g build.Gem, a clientmeta.Action, bonus float64, source string) {
	if !knownCurse(a) || len(curseFields[a.ID].elements) == 0 && a.ID != "VulnerabilityPlayer" {
		warn(r, source, "Для этого проклятия от Длани Чаюлы влияние на цель не рассчитано.")
		return
	}
	part := a.Parts[0]
	if !activeCurse(m, r, part, g.Level, source) {
		return
	}
	slots := r.Stats["ActiveCurses"] + r.Stats["BlockHexSlots"] + float64(len(p.fight.handHexes))
	if slots >= 1+r.Modifiers.Resolve("ExtraCurse", nil).Base || r.Stats[a.ID+"Active"] > 0 || r.Stats[a.ID+"OnHand"] > 0 {
		warn(r, source, "Проклятие Длани Чаюлы уже действует или превышен общий предел проклятий.")
		return
	}
	amount, _, mods := curseEffect(r, g, a, nil, source)
	if mods == nil {
		return
	}
	duration := mods.Resolve("CurseDuration", nil)
	duration.Increased += bonus
	ms := duration.Apply(part.Value(g.Level, effectTime), modifier.Exact)
	v := &blockHex{id: a.ID, amount: amount, duration: effectSeconds(mods, ms)}
	h.hexes = append(h.hexes, v)
	p.fight.handHexes = append(p.fight.handHexes, v)
	r.Stats[a.ID+"OnHand"] = 1
	r.Stats[a.ID+"Duration"] = v.duration
	r.Stats[a.ID+"Magnitude"] = amount
	r.Stats["HandCurseDurationPct"] = bonus
}

func (h *handEffects) addMark(r *calculation.Result, gem build.Gem, a clientmeta.Action, bonus float64, index int, source string) {
	if h.mark != nil || r.Stats["HandMarkSlots"] > 0 || r.Stats["FreezingMarkSeconds"] > 0 {
		warn(r, source, "На цели уже выбрана метка. Чередование нескольких меток не рассчитано.")
		return
	}
	part := a.Parts[0]
	mods := utilityModifiers(r)
	effect := mods.Resolve("MarkEffect", nil)
	effect.Increased += bonus
	read := func(key string) float64 {
		return effect.Apply(part.Value(gem.Level, key)+a.QualityBonus(gem.Quality, key), modifier.Floor)
	}
	switch a.ID {
	case "SnipersMarkPlayer":
		h.bonus = read("enemy_additional_critical_strike_multiplier_against_self")
	case "FreezingMarkPlayer":
		h.bonus = read("freezing_mark_hit_damage_freeze_multiplier_+%_final")
		h.extra = part.Value(gem.Level, "freezing_mark_damage_buff_damage_%_to_gain_as_cold")
	case voltaicAction:
		h.bonus = read("thaumaturgist_mark_hit_damage_electrocute_multiplier_+%")
		h.extra = part.Value(gem.Level, "thaumaturgist_mark_damage_buff_damage_%_to_gain_as_lightning")
	default:
		warn(r, source, fmt.Sprintf("Для метки %s от Длани Чаюлы ещё не рассчитано условие срабатывания.", a.ID))
		return
	}
	h.mark = &damageGroup{id: gem.ID, index: index, automatic: true, rite: &gemRite{id: a.ID, level: gem.Level, part: part}}
	cost := mods.Resolve("ManaCost", nil).Apply(float64(clientmeta.Level(gem.ID, gem.Level).Mana), modifier.Exact)
	h.mark.damage.Stats = map[string]float64{"ManaCost": mods.Resolve("SkillCost", nil).Apply(cost, modifier.Floor)}
	h.duration = effectSeconds(mods, part.Value(gem.Level, effectTime))
	h.cooldown = float64(a.Cooldown[gem.Level][1]) / 1000 / math.Max(.01, mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact))
	r.Stats["HandMarkSlots"] = 1
	r.Stats["HandMarkDuration"] = h.duration
	r.Stats["HandMarkEffectPct"] = effect.Increased
	r.Stats["HandMarkMagnitude"] = h.bonus
	r.Stats["HandMarkManaCost"] = h.mark.damage.Stats["ManaCost"]
}

func (g *damageGroup) applyHand(f *fight) {
	if g.hand != nil && g.damage.ExpectedHits() > 0 {
		g.hand.onHit(f)
	}
}

func (h *handEffects) onHit(f *fight) {
	for _, hex := range h.hexes {
		hex.cast(f)
	}
	g := h.mark
	if g == nil || g.ready > f.now+timeEpsilon || f.now >= f.seconds || !f.pay(g) {
		return
	}
	g.ready = f.now + h.cooldown
	f.gems.add("HandMarkTriggers", 1)
	f.gems.add("HandMarkManaSpent", g.damage.Stats["ManaCost"])
	switch g.rite.id {
	case "SnipersMarkPlayer":
		f.gems.mark.until = f.now + h.duration
		f.gems.mark.bonus = h.bonus
		f.gems.mark.hand = true
		f.gems.mark.remaining = 1
	case "FreezingMarkPlayer":
		m := &f.frost.mark
		m.appliedAt = len(m.starts)
		m.expires = f.now + h.duration
		m.buildup, m.extra = h.bonus, h.extra
		m.duration = g.rite.value(secondTime) / 1000
	case voltaicAction:
		g.damage.Stats["VoltageExtra"] = h.extra
		g.damage.Stats["VoltageQuality"] = h.bonus - g.rite.value("thaumaturgist_mark_hit_damage_electrocute_multiplier_+%")
		f.gems.magic.mark = g
		f.gems.magic.markEnd = f.now + h.duration
	}
}

func (f *fight) applyHandHexes(g *damageGroup) {
	for _, v := range f.handHexes {
		if !v.active(f.now) {
			continue
		}
		d := g.damage
		if v.id == "VulnerabilityPlayer" {
			d.Target.Armour = max(0, d.Target.Armour-v.amount)
		} else {
			d.Target.Resist = maps.Clone(d.Target.Resist)
			for _, element := range curseFields[v.id].elements {
				d.Target.Resist[element] -= v.amount
			}
		}
		g.applyExposure(d)
	}
}
