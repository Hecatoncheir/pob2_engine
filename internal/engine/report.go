package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func (c *Calculator) ReadBuildReport(ctx context.Context, d *build.Document, name string) (json.RawMessage, error) {
	m, err := d.Model()
	if err != nil {
		return nil, err
	}
	r, err := c.Calculate(ctx, d)
	if err != nil {
		return nil, err
	}
	connected, detached := c.connected(m)
	groups, selector := c.groups(m)
	info := row{"name": name, "level": m.Level, "class": m.Class, "ascendancy": m.Ascendancy, "groups": selector, "skills": row{"selected": 1, "entries": []row{{"id": 1, "label": r.Skill}}}}
	addVariants(info, primaryGem(m))
	addMinionOptions(info, m)
	if _, ok := r.Stats[fmt.Sprintf("Group%dRotationPosition", m.MainGroup)]; ok {
		info["rotationPriority"] = m.Groups[m.MainGroup-1].RotationPriority
	}
	items := c.reportItems(m, connected, r)
	equipment := c.reportSlots(m, connected, r)
	config := row{}
	for k, v := range m.Config {
		config[k] = configValue(v)
	}
	return json.Marshal(row{
		"coverageReport":     summarizeCoverage(auditResult(m, r)),
		"configPlaceholders": encounterDefaults(m, r.Stats),
		"equipmentNeeds":     c.equipmentNeeds(connected, r), "combatLog": r.CombatLog, "rulePackage": rules.Active().Status(), "formulaDetails": formulaDetails(r.Stats), "source": source, "clientBuild": clientmeta.ClientBuild(), "dataLeague": clientmeta.League(), "status": r.Status, "stats": r.Stats, "modifiers": r.Modifiers, "issues": r.Issues, "coverage": coverage(r.Issues), "opponent": opponentReport(m, r.Stats), "warnings": messages(r.Issues), "groups": groups, "grantedSkills": r.Granted, "items": items, "slots": equipment,
		"pointDisplay": pointDisplay(m, r.Stats), "pointCounts": pointCounts(connected, r.Stats), "disconnectedNodes": detached, "allocatedNodes": m.Nodes,
		"ascendancyId": m.AscendancyID, "weaponSet": m.WeaponSet, "activeSets": m.ActiveSets, "sets": row{"tree": d.TreeTitles()}, "conditionDefinitions": conditions(), "config": config, "notes": d.NotesText(),
		"snapshot": row{"buildInfo": info, "treeVersion": m.TreeVersion}, "client": len(c.Gems) > 0})
}

func (c *Calculator) reportSlots(m, connected build.Model, r calculation.Result) []row {
	equipment := []row{}
	for _, s := range slots {
		locked := slotSet(s) == 3 && !connected.HasThirdWeaponSet() || s == "Ring 3" && r.Stats["ExtraRing"] == 0
		if locked && m.Slots[s] == 0 {
			continue
		}
		equipment = append(equipment, row{"name": s, "itemId": m.Slots[s], "visible": slotVisible(s, m.WeaponSet)})
	}
	for _, node := range m.Nodes {
		if c.sockets[node] {
			equipment = append(equipment, row{"name": fmt.Sprint("Socket ", node), "nodeId": node, "itemId": m.PassiveJewels[strconv.Itoa(node)]})
		}
	}
	return equipment
}

func (c *Calculator) reportItems(m, connected build.Model, r calculation.Result) []row {
	active := map[int]string{}
	for slot, id := range c.equipped(c.validHands(m, &calculation.Result{})) {
		active[id] = slot
	}
	applied := map[string]bool{}
	for _, mod := range r.Modifiers {
		applied[mod.Source] = true
	}
	items := []row{}
	for _, it := range m.Items {
		item := c.parseItem(it.Raw)
		slot, ok := active[it.ID]
		if ok {
			source := fmt.Sprintf("item.%d.%s.", it.ID, slot)
			item.unknown = slices.DeleteFunc(slices.Clone(item.unknown), func(line unsupportedLine) bool { return applied[source+line.Source] })
		}
		summary := item.summary(it)
		summary["active"] = ok && slotRestriction(connected, slot, item) == nil
		items = append(items, summary)
	}
	return items
}

func pointDisplay(m build.Model, stats map[string]float64) string {
	text := fmt.Sprintf("%.0f", stats["PassivePoints"])
	if m.AscendancyID > 0 {
		text += fmt.Sprintf("  ·  Восхождение %.0f", stats["AscendancyPoints"])
	}
	return text
}

func configValue(v build.ConfigValue) any {
	switch v.Type {
	case "boolean":
		return v.Value == "true"
	case "number":
		n, _ := strconv.ParseFloat(v.Value, 64)
		return n
	default:
		return v.Value
	}
}

func addMinionOptions(info row, m build.Model) {
	skill := primaryGem(m)
	if _, ok := clientmeta.Summon(skill.ID); !ok {
		return
	}
	group := m.Groups[m.MainGroup-1]
	info["minionCount"] = group.MinionCount
	info["minionLevel"] = group.MinionLevel
}

func (c *Calculator) groups(m build.Model) ([]row, row) {
	groups := []row{}
	options := []row{}
	for _, group := range m.Groups {
		label := group.Label
		gems := []row{}
		for i, g := range group.Gems {
			if label == "" {
				label = g.Name
			}
			entry, _ := c.data.Gem(g.ID)
			record := row{"id": g.ID, "name": g.Name, "level": g.Level, "quality": g.Quality, "enabled": g.Enabled, "support": entry.Support, "sourceIndex": i + 1, "skillId": g.SkillID}
			if g.SupportSockets != nil {
				record["supportSocketCount"] = *g.SupportSockets
			}
			gems = append(gems, record)
		}
		options = append(options, row{"id": group.ID, "label": label})
		groups = append(groups, row{"id": group.ID, "label": label, "enabled": group.Enabled, "rotationPriority": group.RotationPriority, "includeInFullDPS": !group.ExcludeFromDPS, "gems": gems, "mainSkill": group.MainSkill})
	}
	return groups, row{"enabled": len(options) > 1, "entries": options, "selected": m.MainGroup}
}
