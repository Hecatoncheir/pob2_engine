package engine

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const paleSovereign = "Pale Sovereign's Demand"
const paleSovereignRU = "Наказ Бледного владыки"

type selectedAffinity struct {
	clientmeta.Affinity
	source string
}

func (e *equipment) readAffinities() {
	if !e.isNamedUnique("Metadata/Items/Jewels/JewelDiamond", paleSovereign, paleSovereignRU) {
		return
	}
	used := map[int]bool{}
	e.unknown = slices.DeleteFunc(e.unknown, func(line unsupportedLine) bool {
		v, ok := clientmeta.LookupAffinity(line.Line)
		if !ok || used[v.Tier] {
			return false
		}
		used[v.Tier] = true
		e.affinities = append(e.affinities, selectedAffinity{v, line.Source})
		return true
	})
}

// KeywordPopups.Equipped исключает флаконы, обереги и самоцветы.
// В seen уже отфильтрованы несовместимые предметы и неактивное оружие.
func affinityEquipment(slot string) bool {
	switch slot {
	case "Helmet", "Body Armour", "Gloves", "Boots", "Belt", "Amulet", "Ring 1", "Ring 2", "Ring 3", "Quiver":
		return true
	}
	return strings.HasPrefix(slot, "Weapon ")
}

func affinityTags(raw string, baseLine int) map[string]bool {
	tags := map[string]bool{}
	for i, line := range strings.Split(raw, "\n") {
		if i < baseLine {
			continue
		}
		line = trimImplicit(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "{enchant}{rune}")))
		for _, tag := range clientmeta.PropertyTags(line) {
			tags[tag] = true
		}
	}
	return tags
}

func (c *Calculator) affinityCounts(m build.Model, seen map[int]string) map[string]int {
	counts := map[string]int{}
	for id, slot := range seen {
		if !affinityEquipment(slot) {
			continue
		}
		item, _ := findItem(m, id)
		for tag := range affinityTags(item.Raw, c.parseItem(item.Raw).baseLine) {
			counts[tag]++
		}
	}
	return counts
}

func (c *Calculator) addAffinities(m build.Model, r *calculation.Result, seen map[int]string) affinityPlan {
	var plan affinityPlan
	var counts map[string]int
	for _, id := range slices.Sorted(maps.Keys(seen)) {
		slot := seen[id]
		if !strings.HasPrefix(slot, "Socket ") {
			continue
		}
		item, _ := findItem(m, id)
		jewel := c.parseItem(item.Raw)
		if len(jewel.affinities) == 0 {
			continue
		}
		source := fmt.Sprintf("item.%d.%s", id, slot)
		if counts != nil {
			diagnostic(r, "invalid", source, "Можно использовать только один самоцвет «Наказ Бледного владыки».")
			continue
		}
		counts = c.affinityCounts(m, seen)
		for _, v := range jewel.affinities {
			plan.selectBonuses(r, v, counts[v.Tag], source+"."+v.source)
		}
	}
	return plan
}

func (p *affinityPlan) selectBonuses(r *calculation.Result, v selectedAffinity, count int, source string) {
	active := min(count, len(v.Bonuses))
	r.Stats["AffinitySteps"] += float64(active)
	r.Stats["AffinityItems."+v.Tag] = float64(count)
	r.Stats["AffinityActive."+strconv.Itoa(v.Tier)+"."+strconv.Itoa(v.Index)] = float64(active)
	for i, b := range v.Bonuses[:active] {
		r.Stats["AffinityStat."+b.Stat] += float64(b.Value)
		rule, ok := affinityRules[b.Stat]
		if !ok {
			warn(r, source, "Нет формулы для родственного свойства "+b.Stat)
			continue
		}
		value := affinityValue{rule, float64(b.Value) * rule.factor, source + ".affinity." + strconv.Itoa(i+1)}
		if rule.condition == "" {
			value.add(r)
		} else {
			*p = append(*p, value)
		}
	}
}
