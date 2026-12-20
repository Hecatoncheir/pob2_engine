package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type blockHex struct {
	id                      string
	amount, delay, duration float64
	windows                 []hexWindow
}

type hexWindow struct{ start, end float64 }

func blockCurse(meta, gem build.Gem) bool {
	profile, ok := clientmeta.Automatic(meta.ID)
	if !ok || !profile.CursesOnly {
		return false
	}
	chains := clientmeta.Actions(gem.ID)
	return len(chains) == 1 && chains[0].Root.Kind == "curse"
}

func prepareBlockCurse(m build.Model, r *calculation.Result, index int, spell build.Gem, supports []build.Gem) *damageGroup {
	spell.Level = equippedSpellLevel(spell, r.Modifiers)
	source := gemSource(index, 1, spell)
	chains := clientmeta.Actions(spell.ID)
	if len(chains) != 1 || !knownCurse(chains[0].Root) || len(chains[0].Root.Parts) == 0 || chains[0].Root.Timing(spell.Level).Cast <= 0 {
		warn(r, source, "Для срабатывания при блоке нужны чары проклятия с известным временем сотворения.")
		return nil
	}
	a := chains[0].Root
	amount, _, mods := curseEffect(r, spell, a, nil, source)
	if mods == nil {
		return nil
	}
	p := a.Parts[0]
	duration := mods.Resolve("CurseDuration", nil).Apply(p.Value(spell.Level, "base_skill_effect_duration")/1000, modifier.Exact)
	h := &blockHex{id: a.ID, amount: amount,
		delay:    mods.Resolve("CurseDelay", nil).Apply(p.Value(spell.Level, "curse_delay_duration_ms")/1000, modifier.Exact),
		duration: mods.Resolve("SkillDuration", nil).Apply(duration, modifier.Exact)}
	if !activeCurse(m, r, p, spell.Level, source) {
		h.duration = 0
	} else if r.Stats["BlockHexSlots"]+r.Stats["ActiveCurses"] >= 1+r.Modifiers.Resolve("ExtraCurse", nil).Base || r.Stats[a.ID+"Active"] > 0 || r.Stats[a.ID+"OnBlock"] > 0 {
		warn(r, source, "Проклятия при блоке делят предел с действующими проклятиями. Замена и чередование сверх предела не рассчитаны.")
		h.duration = 0
	} else {
		r.Stats[a.ID+"OnBlock"] = 1
		r.Stats["BlockHexSlots"]++
	}
	if len(curseFields[a.ID].elements) == 0 || len(supports) > 0 {
		warn(r, source, "Для проклятия при блоке рассчитаны энергия, стоимость и время действия. Влияние на защиту, скорость и локальные поддержки проклятия не рассчитано.")
	}
	amountMana := mods.Resolve("ManaCost", nil).Apply(float64(clientmeta.Level(spell.ID, spell.Level).Mana), modifier.Exact)
	cost := max(0, mods.Resolve("SkillCost", nil).Apply(amountMana, modifier.Floor))
	assumption(r, source, "Проклятие при блоке меняет сопротивления одной цели при последующих прямых попаданиях. При повторном наложении длительность обновляется.")
	return &damageGroup{index: index, id: spell.ID, automatic: true, blockHex: h, damage: native.SkillDamage{Stats: map[string]float64{"ManaCost": cost, "CastSeconds": a.Timing(spell.Level).Cast}, Mods: mods}}
}

func (h *blockHex) cast(f *fight) {
	if h.duration <= 0 {
		return
	}
	start := f.now + h.delay
	if start >= f.seconds {
		return
	}
	end := min(f.seconds, start+h.duration)
	s := f.gems.stats
	s[h.id+"Triggered"]++
	if len(h.windows) == 0 {
		s[h.id+"FirstActive"] = start
	}
	last := len(h.windows) - 1
	if last >= 0 && h.windows[last].end >= start {
		s[h.id+"ActiveSeconds"] += end - h.windows[last].end
		h.windows[last].end = end
		return
	}
	s[h.id+"ActiveSeconds"] += end - start
	h.windows = append(h.windows, hexWindow{start, end})
}

func (h *blockHex) active(now float64) bool {
	for len(h.windows) > 0 && h.windows[0].end <= now+timeEpsilon {
		h.windows = h.windows[1:]
	}
	return len(h.windows) > 0 && h.windows[0].start <= now+timeEpsilon
}

func (f *fight) applyBlockHexes(g *damageGroup) {
	if f.gems.stats["BlockHexSlots"] == 0 {
		return
	}
	var resist map[string]float64
	for _, b := range f.banks {
		if !b.profile.CursesOnly {
			continue
		}
		for _, spell := range b.spells {
			h := spell.blockHex
			if !h.active(f.now) || len(curseFields[h.id].elements) == 0 {
				continue
			}
			if resist == nil {
				resist = map[string]float64{}
				maps.Copy(resist, g.damage.Target.Resist)
			}
			for _, element := range curseFields[h.id].elements {
				resist[element] -= h.amount
			}
		}
	}
	if resist != nil {
		after := g.damage
		after.Target.Resist = resist
		g.applyExposure(after)
	}
}
