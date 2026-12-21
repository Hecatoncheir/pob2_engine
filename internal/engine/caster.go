package engine

import (
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	demonMagusGem = "Metadata/Items/Gems/SkillGemDemonMagus"
	deadRingerGem = "Metadata/Items/Gems/SkillGemDeadRinger"
)

func castsSocketedSpells(id string) bool {
	return id == demonMagusGem || id == deadRingerGem
}

func casterSpell(g build.Gem) bool {
	return g.Enabled && clientmeta.TriggerableSpell(g.ID) && clientmeta.CastSeconds(g.ID) > 0 &&
		!clientmeta.HasTag(g.ID, "HasReservation") && !clientmeta.HasTag(g.ID, "Channel")
}

func matchesCasterSpell(gems []build.Gem, rule clientmeta.Support) bool {
	return castsSocketedSpells(gems[0].ID) && slices.ContainsFunc(gems[1:], func(g build.Gem) bool {
		return casterSpell(g) && rule.MatchesRoot(g.ID)
	})
}

type spellCaster struct {
	spells    []*damageGroup
	next      int
	remaining int
	ready     float64
}

// Повторный призыв и неподходящие активные камни исключаем до расчёта
// резерва. Перед изменением копируем гнёзда, исходная сборка остаётся целой.
func prepareCasters(groups []build.Group, r *calculation.Result) {
	var seen []string
	for i, group := range groups {
		if !included(group, true) || !castsSocketedSpells(group.Gems[0].ID) {
			continue
		}
		root := group.Gems[0]
		if slices.Contains(seen, root.ID) {
			groups[i].Enabled = false
			warn(r, gemSource(i+1, 1, root), "Учтён только один призванный заклинатель этого вида.")
			continue
		}
		seen = append(seen, root.ID)
		gems := slices.Clone(group.Gems)
		for slot, g := range gems[1:] {
			if !g.Enabled || casterSpell(g) || isSupportSlot(root.ID, g) {
				continue
			}
			gems[slot+1].Enabled = false
			warn(r, gemSource(i+1, slot+2, g), "Приспешнику нужны активные чары с временем сотворения без поддержания и резервирования.")
		}
		groups[i].Gems = gems
	}
}

// Сохраняем номера гнёзд для отчёта. Поддержка, применимая к чарам,
// учитывается при сотворении и не усиливает призыв второй раз.
func casterSlots(gems []build.Gem) (slots []int, parent []build.Gem) {
	parent = slices.Clone(gems)
	for i, g := range gems[1:] {
		if !g.Enabled {
			continue
		}
		rule, support := clientmeta.SupportFor(g.ID)
		parent[i+1].Enabled = support && !matchesCasterSpell(gems, rule)
		if !support {
			slots = append(slots, i+1)
		}
	}
	return
}

func (p *rotationPlan) collectCaster(c *Calculator, m build.Model, r *calculation.Result, target native.Target, index int) {
	group := m.Groups[index-1]
	if group.ExcludeFromDPS || !spiritAvailable(r, index) {
		return
	}
	root := group.Gems[0]
	source := gemSource(index, 1, root)
	slots, parent := casterSlots(group.Gems)
	root = leveledSummon(parent, r.Modifiers)
	q, ok := sequenceOf(root)
	if !ok || !q.Root.Parts[0].Has("parent_pays_for_me") {
		warn(r, source, "Нет параметров оплаты чар приспешника.")
		return
	}
	_, extra := c.supportLevels(parent)
	q.quality += extra
	if index == m.MainGroup {
		q.describe(r)
	}
	if len(slots) == 0 {
		diagnostic(r, "missing", source, "Добавьте в группу чары, которые будет применять приспешник.")
		return
	}
	aux := calculation.Result{Stats: map[string]float64{}}
	c.addSupports(m, &aux, index, parent)
	appendSkillIssues(r, aux, index)
	mods := casterModifiers(q, slices.Concat(r.Modifiers, aux.Modifiers), len(slots), source)
	// Число попаданий за применение основного умения героя не относится к призыву.
	target.HitsPerUse = 1
	caster := &spellCaster{}
	for _, slot := range slots {
		g := c.casterDamage(m, r, target, index, slot, mods)
		if g == nil {
			return
		}
		caster.spells = append(caster.spells, g)
	}
	prefix := fmt.Sprintf("Group%d", index)
	r.Stats[prefix+"MinionCount"] = 1
	r.Stats[prefix+"MinionGemLevel"] = float64(q.level)
	r.Stats[prefix+"CasterSpells"] = float64(len(slots))
	r.Stats[prefix+"CasterLifeMorePct"] = q.root("active_skill_minion_life_+%_final")
	p.fight.casters = append(p.fight.casters, caster)
	p.groups = append(p.groups, caster.spells...)
	assumption(r, source, "Приспешник уже призван, остаётся в бою и колдует по порядку гнёзд. Учтено одно попадание за завершённое сотворение. Маной платит персонаж.")
}

// У заклинателя своя скорость и свой критический урон. Модификаторы
// личных чар героя к его приспешнику не переходят.
func casterModifiers(q sequence, mods modifier.List, count int, source string) modifier.List {
	var result modifier.List
	for _, v := range mods {
		switch v.Stat {
		case "MinionDamage", "CompanionDamage":
			v.Stat = "Damage"
		case "MinionPhysicalDamage":
			v.Stat = "Damage.physical"
		case "MinionCastSpeed":
			v.Stat = "Speed.spell"
		case "MinionCritChance":
			v.Stat = "CritChance"
		case "MinionCritBonus":
			v.Stat = "CritBonus"
		default:
			continue
		}
		result = append(result, v)
	}
	bonus := clientmeta.Combat().MonsterCritBonus + clientmeta.Summons().CritBonus
	result.Add("CritBonus", modifier.Base, bonus-clientmeta.CritBonus(), source)
	result.Add("SkillCost", modifier.More, q.root("active_skill_minion_mana_cost_+%_final"), source)
	result.Add("Speed.spell", modifier.More, q.root("meta_demon_cast_speed_multiplier_+%"), source)
	result.Add("Damage", modifier.More, float64(count)*q.root("damage_+%_final_per_skill_socketed_into_minion_gem"), source)
	result.Add("Damage", modifier.More, q.root("meta_demon_caster_supported_skills_damage_+%_final"), source)
	result.Add("Damage", modifier.More, q.root("active_skill_minion_damage_+%_final"), source)
	return result
}

func (c *Calculator) casterDamage(m build.Model, r *calculation.Result, target native.Target, index, slot int, mods modifier.List) *damageGroup {
	gems := slices.Clone(m.Groups[index-1].Gems)
	spell := gems[slot]
	spell.Level = equippedSpellLevel(spell, r.Modifiers)
	spell.Quality += int(r.Stats["SkillQualityBonus"])
	gems[0] = spell
	for i, g := range gems[1:] {
		rule, ok := clientmeta.SupportFor(g.ID)
		gems[i+1].Enabled = g.Enabled && ok && rule.MatchesRoot(spell.ID)
	}
	m.MainGroup = index
	m.Groups = slices.Clone(m.Groups)
	m.Groups[index-1].Gems = gems
	local := calculation.Result{Stats: map[string]float64{}, Modifiers: slices.Clone(mods)}
	element := c.addMainSkill(m, &local)
	applySkillScope(&local, spell)
	applyTiming(&local)
	if element != "" {
		estimateHit(&local, "spell", element, native.Encounter{}, false)
	}
	appendSkillIssues(r, local, index)
	s := local.Stats
	g := &damageGroup{index: index, id: spell.ID, variant: spell.StatSet, casterSlot: slot + 1, automatic: true,
		damage: native.SkillDamage{Target: target, Stats: s, Mods: local.Modifiers}}
	if s["BaseCooldown"] > 0 && s["Cooldown"] <= 0 {
		warn(r, gemSource(index, slot+1, spell), "Не определена перезарядка чар приспешника.")
		return nil
	}
	_, mana := s["ManaCost"]
	if !mana || s["BaseLifeCost"] > 0 || s["LifeCost"] > 0 || s["AverageDamage"] <= 0 || !g.prepare() {
		warn(r, gemSource(index, slot+1, spell), "Для этих вложенных чар не удалось определить попадание, время или затраты маны. Очередь приспешника не рассчитана.")
		return nil
	}
	return g
}
