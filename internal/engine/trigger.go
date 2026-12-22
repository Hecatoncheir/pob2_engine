package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type triggerBank struct {
	blockInterval, nextBlock                   float64
	cost, period, cooldown, ready, invocations float64
	nextInvocation                             float64
	index                                      int
	profile                                    clientmeta.Trigger
	spells                                     []*damageGroup
	capacity, gain, refund, energy, power      float64
	external                                   float64
	override                                   bool
	manualLight, manualHeavy                   bool
	generated, fired                           float64
}

func (b *triggerBank) setup(m build.Model, gem build.Gem, mods modifier.List, r *calculation.Result) {
	blockQuality := b.blockQuality(gem, r)
	t := b.profile
	quality := float64(gem.Quality) / 1000
	b.power = configured(m, "enemyPower", 1)
	b.gain = mods.Resolve("EnergyGain", nil).Apply(100, modifier.Exact)/100 + (t.Gain[gem.Level]+t.Quality["energy"]*quality)/100
	b.refund = mods.Resolve("RefundHalf", nil).Base / 200
	if t.Cap == 0 {
		b.capacity = mods.Resolve("EnergyCapacity", nil).Apply(b.capacity, modifier.Exact)
	}
	b.manualLight = m.Config["meleeStunsPerSecond"].Value != ""
	b.manualHeavy = m.Config["meleeHeavyStunsPerSecond"].Value != ""
	b.override = m.Config["triggerEnergyRate"].Value != ""
	b.external = configured(m, "triggerEnergyRate", b.externalRate(m))
	source := fmt.Sprintf("gem.%d.trigger", b.index)
	if t.Cap > 0 {
		b.invocation(m, gem, mods, r, source)
	}
	if len(t.Quality) == 0 && !blockQuality {
		warnQuality(r, gem, source)
	}
	if b.override {
		return
	}
	if rate := configured(m, "blockRate", 0); t.CursesOnly && rate > 0 {
		b.blockInterval = 1 / rate
		b.nextBlock = b.blockInterval
		b.external = 0
		assumption(r, source, "Блоки происходят через равные интервалы. Энергия начисляется целиком за каждый блок.")
	}
	b.checkSource(m, r, source)
	b.checkEvents(m, r, source)
}

func (b *triggerBank) checkSource(m build.Model, r *calculation.Result, source string) {
	t := b.profile
	if t.Block > 0 && m.Config["blockRate"].Value == "" {
		warn(r, source, "Для энергии при блоке укажите число блокирований в секунду.")
	}
	if t.Channel > 0 && m.Config["channelUptime"].Value == "" {
		warn(r, source, "Укажите долю времени поддержания умения.")
	}
	if t.Freeze > 0 && m.Config["freezeRate"].Value == "" && m.Config["freezeThreshold"].Value == "" {
		warn(r, source, "Для энергии от заморозки укажите её порог либо число заморозок в секунду.")
	}
	if (t.Critical+t.Ignite) > 0 && m.Config["enemyAilmentThreshold"].Value == "" {
		warn(r, source, "Для энергии за критические удары и поджог задайте порог состояний цели или энергию в секунду.")
	}
}

func (b *triggerBank) externalRate(m build.Model) float64 {
	t := b.profile
	channel := configured(m, "channelUptime", 0) / 100
	return b.eventRate(m) + t.Freeze*b.power*configured(m, "freezeRate", 0) + t.Block*configured(m, "blockRate", 0) + max(0, t.Channel*channel-t.Loss*(1-channel))
}

// Энергию попаданий начисляем только вручную применённым умениям.
// Базовые затраты энергии и штраф урона принадлежат вложенному эффекту.
func (b *triggerBank) fromHit(e native.Events, frozen bool) float64 {
	if b.override {
		return 0
	}
	t := b.profile
	gain := t.Critical*e.Critical + t.Ignite*e.Ignite + t.Shock*e.Shock
	if frozen {
		gain += t.Freeze
	}
	return b.power * gain
}

func energySupport(rule clientmeta.Support, id string) bool {
	e := rule.Effects
	return rule.Matches(id) && (e["energy"] != 0 || e["refundHalf"] != 0 || e["capacity"] != 0)
}

func splitTrigger(gems []build.Gem, r *calculation.Result, index int) (meta, spells, supports []build.Gem) {
	meta = []build.Gem{gems[0]}
	for i, g := range gems[1:] {
		if !g.Enabled {
			continue
		}
		if rule, ok := clientmeta.SupportFor(g.ID); ok {
			if energySupport(rule, gems[0].ID) {
				meta = append(meta, g)
			} else {
				supports = append(supports, g)
			}
			continue
		}
		if clientmeta.TriggerableSpell(g.ID) || blockCurse(gems[0], g) {
			spells = append(spells, g)
			continue
		}
		warn(r, gemSource(index, i+2, g), "Вложенный камень не является доступными для срабатывания чарами.")
	}
	return
}

func (c *Calculator) triggerSpells(ctx context.Context, m build.Model, r *calculation.Result, target native.Target, b *triggerBank) error {
	index := b.index
	meta, spells, supports := splitTrigger(m.Groups[index-1].Gems, r, index)
	if b.profile.CursesOnly && m.MainGroup == index {
		if q, ok := sequenceOf(meta[0]); ok {
			q.describe(r)
		}
	}
	if _, ok := b.profile.Gain[meta[0].Level]; !ok && len(b.profile.Gain) > 0 {
		warn(r, gemSource(index, 1, meta[0]), "Для этого уровня метакамня нет параметров срабатывания.")
		return nil
	}
	aux := calculation.Result{Stats: map[string]float64{}}
	c.addSupports(m, &aux, index, meta)
	appendSkillIssues(r, aux, index)
	for _, spell := range spells {
		if tag := b.profile.Element; tag != "" && !clientmeta.HasTag(spell.ID, tag) {
			warn(r, gemSource(index, 1, spell), "Стихия вложенного умения не соответствует условию срабатывания.")
			continue
		}
		g, err := c.triggerSpell(ctx, m, b, spell, supports, target, r)
		if err != nil {
			return err
		}
		if g == nil {
			continue
		}
		b.spells = append(b.spells, g)
		cast := clientmeta.CastSeconds(spell.ID)
		if g.blockHex != nil {
			cast = g.damage.Stats["CastSeconds"]
		}
		b.capacity += cast * 1000 / b.profile.MSPerEnergy
	}
	if b.capacity <= 0 {
		warn(r, gemSource(index, 1, meta[0]), "Для срабатывания добавьте в ту же группу активный камень чар с известным временем сотворения.")
		return nil
	}
	aux.Modifiers.Add("RefundHalf", modifier.Base, r.Modifiers.Resolve("HalfEnergyRefund", nil).Base, "tree.meta")
	if clientmeta.HasTag(meta[0].ID, "Invocation") {
		if r.Modifiers.Resolve("TimedInvocation", nil).Known {
			b.nextInvocation = 2
			aux.Modifiers.Add("EnergyCapacity", modifier.More, -50, "tree.invocation")
		}
		aux.Modifiers.Add("RefundHalf", modifier.Base, r.Modifiers.Resolve("HalfInvocationCostChance", nil).Base, "tree.invocation")
		aux.Modifiers.Add("EnergyCapacity", modifier.Increase, r.Modifiers.Resolve("InvocationMaxEnergy", nil).Increased, "tree.invocation")
	}
	aux.Modifiers.Add("EnergyGain", modifier.Increase, r.Modifiers.Resolve("MetaEnergy", nil).Increased, "tree.meta")
	b.setup(m, meta[0], aux.Modifiers, r)
	return nil
}

func (c *Calculator) triggerSpell(ctx context.Context, m build.Model, b *triggerBank, spell build.Gem, supports []build.Gem, target native.Target, r *calculation.Result) (*damageGroup, error) {
	if b.profile.CursesOnly {
		return prepareBlockCurse(m, r, b.index, spell, supports), nil
	}
	invocation := clientmeta.HasTag(m.Groups[b.index-1].Gems[0].ID, "Invocation")
	m.MainGroup = b.index
	m.Groups = slices.Clone(m.Groups)
	m.Groups[b.index-1].Gems = append([]build.Gem{spell}, supports...)
	skill := calculation.Result{Stats: map[string]float64{}}
	if invocation {
		skill.Modifiers.Add("Damage.spell", modifier.Increase, r.Modifiers.Resolve("InvokedSpellDamage", nil).Increased, "tree.invocation")
		skill.Modifiers.Add("CritBonus", modifier.Increase, r.Modifiers.Resolve("InvocationCritBonus", nil).Increased, "tree.invocation")
	}
	if b.profile.Increase != 0 {
		skill.Modifiers.Add("Damage", modifier.Increase, b.profile.Increase, "trigger.spell")
	}
	if b.profile.Free {
		skill.Modifiers.Add("NoManaCost", modifier.Base, 1, "trigger.spell")
	}
	skill.Modifiers.Add("Triggered", modifier.Base, 1, "trigger.spell")
	skill.Modifiers.Add("Damage", modifier.More, b.profile.Damage, fmt.Sprintf("gem.%d.trigger", b.index))
	result, err := c.evaluateSkill(ctx, m, skill)
	if err != nil {
		return nil, err
	}
	appendSkillIssues(r, result, b.index)
	g := &damageGroup{index: b.index, id: spell.ID, variant: spell.StatSet, automatic: true, damage: native.SkillDamage{Target: target, Stats: result.Stats, Mods: result.Modifiers}}
	if !g.prepare() || clientmeta.CastSeconds(spell.ID) <= 0 {
		warn(r, gemSource(b.index, 1, spell), "Для вложенных чар неизвестны урон или базовое время применения.")
		return nil, nil
	}
	g.prepareSpellEvents(m, r)
	g.prepareDot(m, r)
	warnThreshold(r, result.Stats, target)
	return g, nil
}
