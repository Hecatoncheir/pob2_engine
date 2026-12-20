package engine

import (
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	viperSupport = "SupportCloudOfVipersPlayer"
	shadeSupport = "SupportVolatileShadesPlayer"
)

// Эти поддержки реагируют на созданный объект. Отдельное попадание
// владельца не означает ни появления облака, ни гибели тени.
func (g *damageGroup) prepareOrigin(m build.Model, r *calculation.Result, mod modifier.Modifier, storms bool) {
	gems := m.Groups[g.index-1].Gems
	c := clientmeta.Actions(gems[int(mod.Value)].ID)[0]
	a, ok := linkedEventAction(c, clientmeta.HasTag(g.id, "Attack"))
	if !ok || storms || g.minion || g.automatic {
		warn(r, mod.Source, "Нет источника события поддержки в этой ротации.")
		return
	}
	level := g.triggerLevel(gems[0].Level)
	v := g.originHit(a, level)
	if v.hit.damage.Stats["AverageDamage"] <= 0 || !v.prepareCooldown(a, level) {
		warn(r, mod.Source, "Для действия поддержки не определены базовый урон или перезарядка.")
		return
	}
	if c.Root.ID == viperSupport {
		if !g.prepareVipers(v, a.Parts[0], level) {
			warn(r, mod.Source, "Для укусов гадюк требуется облако газа с известным временем контакта.")
			return
		}
		assumption(r, mod.Source, "Первый укус следует через интервал после контакта с газом. Перекрывающиеся облака одной группы делят частоту укусов и предел гадюк на цели. Подрыв прекращает новые укусы.")
	} else {
		if !g.shadeDeaths() {
			warn(r, mod.Source, "Для этой группы нет событий гибели теней.")
			return
		}
		g.shadeBlast = v
		assumption(r, mod.Source, "Взрыв учитывается при заданной гибели тени до истечения её срока. Замена старой тени и окончание срока взрыва не вызывают. Цель находится в радиусе взрыва.")
	}
	g.children = append(g.children, v)
}

func (g *damageGroup) originHit(a clientmeta.Action, level int) *childAttack {
	p := a.Parts[0]
	if a.Kind == "spell" {
		base := (p.Value(level, "spell_minimum_base_physical_damage") + p.Value(level, "spell_maximum_base_physical_damage")) / 2
		return triggeredPart(g, a, level, "Physical", base)
	}
	base := g.damage
	if base.Stats["AcidLevel"] > 0 {
		// У смеси вместо оружия используется собственный диапазон.
		base.Stats = maps.Clone(base.Stats)
		g.setConcoctionRange(base.Stats, level)
	}
	if p.Has("apply_modifiers_to_damage_with_shades") {
		base.Mods = slices.Clone(base.Mods)
		addPer(&base.Mods, "ShadeDamage", "Damage", 1)
	}
	hit := &damageGroup{id: a.ID, index: g.index, automatic: true, grantedAttack: true, damage: childDamage(base, a, level, false)}
	return &childAttack{hit: hit}
}

func (g *damageGroup) shadeDeaths() bool {
	return g.blades != nil && g.series != nil && g.series.id == shadowAssault || g.sequence != nil && g.sequence.kind == "shade"
}

func (f *fight) initialShades(g *damageGroup) {
	b := g.blades
	if b == nil || !b.dies || g.shadeBlast == nil || len(b.expiry) == 0 {
		return
	}
	f.queueAttack(scheduledAttack{at: b.lifetime, event: func(f *fight) {
		for _, end := range b.expiry {
			if end == b.lifetime {
				g.shadeBlast.tryLaunch(f, 1)
			}
		}
	}})
}
func (b *bladeSeries) watchShade(f *fight, g *damageGroup) {
	if !b.dies || g.shadeBlast == nil || b.limit == 0 {
		return
	}
	at := f.now + b.lifetime
	f.queueAttack(scheduledAttack{at: at, event: func(f *fight) {
		// Превращённая или вытесненная тень уже не может погибнуть.
		if slices.Contains(b.expiry, at) {
			g.shadeBlast.tryLaunch(f, 1)
		}
	}})
}

func (g *damageGroup) explodeShade(f *fight, delay float64) {
	if v := g.shadeBlast; v != nil {
		f.queueAttack(scheduledAttack{at: f.now + delay, event: func(f *fight) { v.tryLaunch(f, 1) }})
	}
}
