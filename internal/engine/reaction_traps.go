package engine

import (
	"context"
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"slices"
)

const weaverID = "Metadata/Items/Gems/SkillGemWeaverTrap"

func isSupportSlot(base string, g build.Gem) bool {
	if !g.Enabled {
		return false
	}
	switch base {
	case demonMagusGem, deadRingerGem:
		_, ok := clientmeta.SupportFor(g.ID)
		return ok
	case mercenaryGem, squireGem:
		return !clientmeta.HasTag(g.ID, "Attack") || clientmeta.HasTag(g.ID, "Support")
	case mortarID:
		_, ok := clientmeta.Grenade(g.ID)
		return !ok
	case weaverID:
		return !socketedTrap(g.ID)
	case pounceGem:
		a, ok := handSocket(g.ID)
		return !ok || !a.Has("Mark")
	case handGem:
		_, ok := handSocket(g.ID)
		return !ok
	}
	return true
}

func (g *damageGroup) socketSequence(gem build.Gem) sequence {
	q, _ := sequenceOf(gem)
	if n := int(g.damage.Stats["EffectiveGemQuality"]); n > 0 {
		q.quality = n
	}
	if n := int(g.damage.Stats["ChainLevel"]); n > 0 {
		q.level = n
	}
	return q
}

func socketedTrap(id string) bool {
	root, _, ok := clientmeta.LinkedAttack(id)
	return ok && root.Has("ThrowsTrap")
}

// Каждая вложенная ловушка сохраняет собственную шкалу урона,
// время взведения, запас применений и перезарядку.
func (p *rotationPlan) planWeaver(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, g *damageGroup) error {
	group := m.Groups[g.index-1]
	m.Groups = slices.Clone(m.Groups)
	q := g.socketSequence(group.Gems[0])
	a := &actionSeries{kind: "weaver", sequence: q, owner: g, reaction: &reactionState{}}
	cost := 0.
	for _, gem := range group.Gems[1:] {
		if !gem.Enabled || !socketedTrap(gem.ID) {
			continue
		}
		m.Groups[g.index-1].Gems = trapGems(gem, group.Gems[1:])
		h, err := c.socketedDamage(ctx, m, r, g)
		if err != nil {
			return err
		}
		if h == nil {
			continue
		}
		a.weaverCooldown(h, r)
		a.hits = append(a.hits, h)
		cost += h.damage.Stats["ManaCost"]
	}
	if len(a.hits) == 0 {
		missing(r, fmt.Sprintf("gem.%d.traps", g.index), "Вставьте в группу хотя бы одну доступную ловушку и выберите подходящее оружие.")
		return nil
	}
	cost = math.Floor(cost * q.root("meta_skill_base_costs_equals_%_total_base_costs_from_all_socketed_skills") / 100)
	g.damage.Stats["BaseManaCost"] = cost
	g.damage.Stats["ManaCost"] = cost
	p.registerSequence(g, a, r)
	return nil
}

// Качество относится к перезарядке вложенных ловушек. Их запас
// применений, скорость броска и собственные модификаторы не меняются.
func (a *actionSeries) weaverCooldown(h *damageGroup, r *calculation.Result) {
	s := h.damage.Stats
	if s["BaseCooldown"] <= 0 || len(a.Linked) != 1 {
		return
	}
	rate := effectRecovery(h.damage.Mods, a.Linked[0], a.quality, modifier.Scope{"trap": true})
	if rate <= 0 {
		return
	}
	s["Cooldown"] = s["BaseCooldown"] / rate
	r.Stats[fmt.Sprintf("Group%dTrap%dCooldown", a.owner.index, len(a.hits)+1)] = s["Cooldown"]
}

func trapGems(gem build.Gem, others []build.Gem) []build.Gem {
	gems := []build.Gem{gem}
	for _, v := range others {
		if !socketedTrap(v.ID) {
			gems = append(gems, v)
		}
	}
	return gems
}

func (c *Calculator) socketedDamage(ctx context.Context, m build.Model, r *calculation.Result, g *damageGroup) (*damageGroup, error) {
	skill, err := c.secondary(ctx, m, g.index)
	if err != nil {
		return nil, err
	}
	appendSkillIssues(r, skill, g.index)
	id := m.Groups[g.index-1].Gems[0].ID
	_, hit, _ := clientmeta.LinkedAttack(id)
	h := &damageGroup{id: id, index: g.index}
	h.damage.Stats = skill.Stats
	h.damage.Stats["SocketedTrap"] = 1
	h.damage.Mods = skill.Modifiers
	h.damage.Target = g.damage.Target
	m.MainGroup = 0
	if !h.prepareLinked(r, m, hit) {
		return nil, nil
	}
	return h, nil
}

func (a *actionSeries) throwSocketed(f *fight) {
	count := len(a.hits)
	if f.now < f.gems.gifts.trapEnd {
		count += f.gems.gifts.trapExtra
	}
	slot := 0
	for i := range count {
		h := a.nextSocket(f, &slot)
		if h == nil {
			break
		}
		f.useOrdnance(&h.link.useStock, h.damage.Stats)
		h.uses++
		f.place(h)
		a.reaction.events++
		if i >= len(a.hits) {
			f.gems.add("ContingencyExtra", 1)
		}
	}
	next := f.seconds
	for _, h := range a.hits {
		if f.stockReady(&h.link.useStock, h.damage.Stats) {
			next = f.now
			break
		}
		next = min(next, h.link.next)
	}
	a.owner.ready = max(next, a.owner.ready)
}

func (a *actionSeries) nextSocket(f *fight, slot *int) *damageGroup {
	for range a.hits {
		h := a.hits[*slot]
		*slot = (*slot + 1) % len(a.hits)
		if f.stockReady(&h.link.useStock, h.damage.Stats) {
			return h
		}
	}
	return nil
}
