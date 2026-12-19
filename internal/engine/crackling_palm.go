package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	cracklingPalmGem    = "Metadata/Items/Gems/SkillGemCracklingPalm"
	cracklingPalmAction = "CracklingPalmPlayer"
	cracklingPalmBolt   = "CracklingPalmBoltPlayer"
	gelidPalmGem        = "Metadata/Items/Gems/SkillGemGelidPalm"
	gelidPalmBolt       = "GelidPalmBoltPlayer"
)

func isPalmSkill(id string) bool { return id == cracklingPalmGem || id == gelidPalmGem }

func palmPrefix(id string) string {
	if id == gelidPalmGem {
		return "GelidPalm"
	}
	return "CracklingPalm"
}

func (c *Calculator) hasPalmSource(m build.Model, id string) bool {
	item, err := findItem(m, m.Slots["Gloves"])
	if err != nil {
		return false
	}
	gloves := c.parseItem(item.Raw)
	const base = "Metadata/Items/Armours/Gloves/FourGlovesDexInt"
	normal := gloves.isNamedUnique(base+"6", "Thunderfist", "Кулаки грома")
	if !stonefistAllocated(m) {
		return id == cracklingPalmGem && normal
	}
	return id == gelidPalmGem && (normal ||
		gloves.isNamedUnique(base+"Ascendancy", "Thunderfist", "Кулаки грома") ||
		gloves.isNamedUnique(base+"AscendancyVerisium", "Thunderfist", "Кулаки грома"))
}

func palmEquipmentHint(id string) string {
	if id == gelidPalmGem {
		return "«Ледяную длань» даруют «Кулаки грома» с выбранным узлом «Путь каменного кулака»."
	}
	return "«Искрящуюся ладонь» даруют «Кулаки грома» на основе «Практичные обмотки»."
}

func palmBoltStats(r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[1]
	const radius = "active_skill_base_area_of_effect_radius"
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["BaseSkillRadius"] = p.Value(g.Level, radius)
	s["QualityRadius"] = a.QualityBonus(g.Quality, radius)
	prefix := palmPrefix(g.ID)
	s[prefix+"Limit"] = p.Value(g.Level, "thunderfist_number_of_bolts_delays")
	s[prefix+"WindowSeconds"] = p.Value(g.Level, "thunderfist_bolt_delay_ms") / 1000
	element := "lightning"
	if g.ID == gelidPalmGem {
		element = "cold"
		freeze := p.Value(g.Level, "active_skill_hit_damage_freeze_multiplier_+%_final")
		s["ColdHitFreezePct"] = freeze
		r.Modifiers.Add("FreezeBuildup", modifier.More, freeze, source)
		warn(r, source, "Разрушение ледяных кристаллов порывом пока не рассчитано.")
	}
	r.Modifiers.Add("AddedMin."+element, modifier.Base, p.Value(g.Level, "attack_minimum_added_"+element+"_damage"), source)
	r.Modifiers.Add("AddedMax."+element, modifier.Base, p.Value(g.Level, "attack_maximum_added_"+element+"_damage"), source)
	warn(r, source, "Умение срабатывает после попадания в ближнем бою без оружия. В расчёте оно поражает одну цель в момент исходного попадания. Геометрия области, точная задержка и привязка лимита к игровым кадрам требуют проверки.")
}

type palmTrigger struct {
	hit    *damageGroup
	active []float64
	credit remainder
	limit  int
	window float64
}

func (p *rotationPlan) preparePalm(g *damageGroup, r *calculation.Result) {
	if p.fight.palmBolts.hit != nil {
		warn(r, "rotation.palm", "Используется первая включённая группа умения от «Кулаков грома».")
		return
	}
	g.automatic = true
	g.damage.Target.HitsPerUse = 1
	prefix := palmPrefix(g.id)
	s := g.damage.Stats
	p.fight.palmBolts = palmTrigger{hit: g, limit: int(s[prefix+"Limit"]), window: s[prefix+"WindowSeconds"]}
	p.groups = append(p.groups, g)
}

func (p *palmTrigger) admit(at, hits float64) int {
	for len(p.active) > 0 && p.active[0]+p.window <= at+timeEpsilon {
		p.active = p.active[1:]
	}
	count := min(int(p.credit.take(hits)), max(0, p.limit-len(p.active)))
	for range count {
		p.active = append(p.active, at)
	}
	return count
}

func (f *fight) palmContact(source *damageGroup) {
	p := &f.palmBolts
	if p.hit == nil || source.minion || source.automatic || !clientmeta.HasTag(source.id, "Melee") {
		return
	}
	for range p.admit(f.now, source.damage.ExpectedHits()) {
		p.hit.uses++
		f.extraStrike(p.hit, 1)
	}
}
