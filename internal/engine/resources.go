package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
)

var resourceParams = []struct{ key, label, stat string }{
	{"campaignSpirit", "Дух за награды кампании", "Spirit"},
	{"lifeReserved", "Дополнительно зарезервировано здоровья", "LifeReserved"},
	{"manaReserved", "Дополнительно зарезервировано маны", "ManaReserved"},
	{"spiritReserved", "Дополнительно зарезервировано духа", "SpiritReserved"},
}

func resourceCondition(r *calculation.Result, key, text string) bool {
	for _, p := range resourceParams {
		if p.key != key {
			continue
		}
		if text == "" {
			return true
		}
		v, ok := parseNumber(text)
		if !ok || v < 0 || math.Trunc(v) != v {
			warn(r, "config."+key, "Для поля «"+p.label+"» нужно неотрицательное целое число. Значение пропущено.")
			return true
		}
		r.Modifiers.Add(p.stat, modifier.Base, v, "config."+key)
		return true
	}
	return false
}

func addResources(m build.Model, r *calculation.Result) {
	free := chosenKalguur(m, r)
	for i, g := range m.Groups {
		if i == free {
			continue
		}
		if g.Enabled && len(g.Gems) > 0 && g.Gems[0].Enabled {
			if hasSummon(g.Gems[0]) {
				reserveSummons(m, r, i+1, g.Gems)
			} else {
				reserveGroup(r, i+1, g.Gems)
			}
		}
	}
	if r.Modifiers.Resolve("EldritchBattery", nil).Known {
		r.Modifiers.Add("ManaBonus", modifier.Base, r.Stats["EnergyShield"], "tree.battery")
		r.Stats["EnergyShield"] = 0
	}
	pools, err := resource.Calculate(m.Class, max(1, m.Level), r.Stats["Str"], r.Stats["Int"], &r.Modifiers)
	if err != nil {
		warn(r, "resources", err.Error())
		return
	}
	r.Stats["EnergyShield"] += r.Modifiers.Resolve("ConvertedShield", nil).Base
	putPool(r, "Life", pools.Life)
	putPool(r, "Mana", pools.Mana)
	putPool(r, "Spirit", pools.Spirit)
	for _, message := range pools.Warnings() {
		warn(r, "resources", message)
	}
}

func putPool(r *calculation.Result, name string, pool resource.Pool) {
	r.Stats[name] = pool.Maximum
	r.Stats[name+"Reserved"] = pool.Reserved
	r.Stats[name+"Unreserved"] = pool.Available
	r.Stats[name+"ReservationDeficit"] = pool.Deficit
}

func reserveGroup(r *calculation.Result, index int, gems []build.Gem) {
	rule := resource.Skill(gems[0].ID)
	source := gemSource(index, 1, gems[0])
	if variableReservation(r, rule, source, gems[0].ID) {
		return
	}
	reserveCount(r, index, gems, 1)
}
func reserveCount(r *calculation.Result, index int, gems []build.Gem, count int) {
	if count == 0 {
		return
	}
	rule := resource.Skill(gems[0].ID)
	source := gemSource(index, 1, gems[0])
	var costs modifier.List
	for i, g := range gems {
		if !g.Enabled {
			continue
		}
		addGemCost(r, rule, &costs, g, gemSource(index, i+1, g))
	}
	local := append(modifier.List(nil), r.Modifiers...)
	if local.Resolve("TwinCompanions", nil).Known {
		bonus := -20.
		if clientmeta.HasTag(gems[0].ID, "CreatesCompanion") || clientmeta.HasTag(gems[0].ID, "Companion") {
			bonus = 30
		}
		local.Add("SpiritEfficiency", modifier.More, bonus, "tree.companions")
	}
	if local.Resolve("SceptreTalisman", nil).Known && !clientmeta.HasTag(gems[0].ID, "Minion") {
		local.Add("SpiritEfficiency", modifier.More, -50, "tree.talisman")
	}
	if a, ok := utilityAction(gems[0].ID); ok && a.Root.Has("HasReservation") {
		local.Add("SpiritEfficiency", modifier.Increase, a.Root.Quality["base_reservation_efficiency_+%"]*float64(gems[0].Quality)/1000, source+".quality")
	}
	if t, ok := clientmeta.Automatic(gems[0].ID); ok {
		local.Add("SpiritEfficiency", modifier.Increase, t.Quality["reservation"]*float64(gems[0].Quality)/1000, source+".quality")
	}
	for range count {
		start := len(local)
		if err := rule.Reserve(&local, costs, source); err != nil {
			warn(r, source, err.Error())
			return
		}
		r.Modifiers = append(r.Modifiers, local[start:]...)
	}
}

func addGemCost(r *calculation.Result, rule resource.Rule, costs *modifier.List, g build.Gem, source string) {
	if conversion := resource.Skill(g.ID).LifePerSpirit; conversion > 0 {
		if rule.Has("CreatesMinion") || !rule.Has("Persistent") {
			warn(r, source, "Для этого умения нельзя заменить резерв духа резервом здоровья. Поддержка пропущена.")
			return
		}
		if costs.Resolve("LifePerSpirit", nil).Known {
			warn(r, source, "Повторная замена резерва пропущена.")
			return
		}
		costs.Add("LifePerSpirit", modifier.Base, float64(conversion), source)
		return
	}
	if extra := clientmeta.ReservationBonus(g.ID, g.Level); extra != 0 {
		costs.Add("SpiritCost", modifier.More, extra, source)
	}
	amount, err := rule.Cost(g.ID, g.Level)
	if err != nil {
		warn(r, source, err.Error())
		return
	}
	if amount > 0 {
		costs.Add("SpiritCost", modifier.Base, float64(amount), source)
	}
}

func variableReservation(r *calculation.Result, rule resource.Rule, source, id string) bool {
	if id == "Metadata/Items/Gems/SkillGemSummonSpectre" {
		warn(r, source, "Резерв зависит от выбранного существа. Укажите его дополнительно в условиях расчёта.")
		return true
	}
	if rule.FreeMinions > 0 {
		warn(r, source, fmt.Sprintf("Бесплатных приспешников — %d. Резерв остальных задайте в условиях расчёта.", rule.FreeMinions))
		return true
	}
	if rule.Has("CreatesSkeletonMinion") {
		warn(r, source, "Резерв рассчитан за одного приспешника. Для остальных укажите дополнительный резерв духа.")
	}
	return false
}

func reservationLine(g gem, level int) string {
	amount, err := resource.Reservation(g.ID, level)
	if err != nil || amount == 0 {
		return ""
	}
	return fmt.Sprintf("Базовый резерв духа — %d", amount)
}
