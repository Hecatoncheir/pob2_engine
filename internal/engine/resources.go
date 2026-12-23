package engine

import (
	"fmt"
	"math"
	"slices"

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
	reserveResources(m, r, func(gems []build.Gem) []build.Gem { return gems })
}

func reserveResources(m build.Model, r *calculation.Result, effective func([]build.Gem) []build.Gem) {
	free := chosenKalguur(m, r)
	for i, g := range m.Groups {
		if !included(g, true) {
			continue
		}
		switch {
		case i == free:
			// Кузница Кадигана отменяет только собственный резерв умения.
			reserveCount(r, i+1, effective(g.Gems), 1)
		case g.Gems[0].ID == clientmeta.SpectreGem:
			reserveSpectres(m, r, i+1, effective(g.Gems))
		case resource.Skill(g.Gems[0].ID).Has("CreatesSkeletonMinion"):
			reserveSummons(m, r, i+1, g.Gems)
		case g.Gems[0].ID == beastGem:
			reserveBeast(m, r, i+1, effective(g.Gems))
		default:
			reserveGroup(r, i+1, effective(g.Gems))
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

// Качество от совместимых поддержек действует только в своей группе.
// Не меняем документ и не прибавляем бонус второй раз при расчёте урона.
func (c *Calculator) reservationGems(gems []build.Gem) []build.Gem {
	if len(gems) < 2 || reservationFactor(gems[0].ID) == 0 {
		return gems
	}
	_, bonus := c.supportLevels(gems)
	if bonus <= 0 {
		return gems
	}
	local := slices.Clone(gems)
	local[0].Quality += bonus
	return local
}

const efficiencyQuality = "base_reservation_efficiency_+%"

func reservationFactor(id string) float64 {
	chains := clientmeta.Actions(id)
	if len(chains) == 1 && chains[0].Root.Has("HasReservation") {
		if factor := chains[0].Root.Quality[efficiencyQuality]; factor != 0 {
			return factor
		}
	}
	// Для автоматических умений без основной шкалы остаётся профиль клиента.
	if t, ok := clientmeta.Automatic(id); ok {
		return t.Quality["reservation"]
	}
	return 0
}

func reserveGroup(r *calculation.Result, index int, gems []build.Gem) {
	rule := resource.Skill(gems[0].ID)
	source := gemSource(index, 1, gems[0])
	if variableReservation(r, rule, source) {
		return
	}
	reserveCount(r, index, gems, 1)
}
func reserveCount(r *calculation.Result, index int, gems []build.Gem, count int) {
	reserveWithBase(r, index, gems, count, 0)
}

func reserveWithBase(r *calculation.Result, index int, gems []build.Gem, count int, base float64) {
	if count == 0 {
		return
	}
	rule := resource.Skill(gems[0].ID)
	source := gemSource(index, 1, gems[0])
	costs := reservationCosts(r, rule, index, gems, base, source)
	local := reservationModifiers(r, index, gems[0], costs, source)
	for range count {
		start := len(local)
		if err := rule.Reserve(&local, costs, source); err != nil {
			warn(r, source, err.Error())
			return
		}
		r.Modifiers = append(r.Modifiers, local[start:]...)
	}
}

func reservationCosts(r *calculation.Result, rule resource.Rule, index int, gems []build.Gem, base float64, source string) modifier.List {
	var costs modifier.List
	if base > 0 {
		costs.Add("SpiritCost", modifier.Base, base, source)
	}
	skipBase := r.Stats["KalguurFreeGroup"] == float64(index) || gems[0].ID == clientmeta.SpectreGem && base > 0
	for i, g := range gems {
		freeBase := i == 0 && skipBase
		if !g.Enabled || freeBase {
			continue
		}
		addGemCost(r, rule, &costs, g, gemSource(index, i+1, g))
	}
	return costs
}

func reservationModifiers(r *calculation.Result, index int, gem build.Gem, costs modifier.List, source string) modifier.List {
	local := slices.Clone(r.Modifiers)
	if local.Resolve("TwinCompanions", nil).Known {
		bonus := -20.
		if clientmeta.HasTag(gem.ID, "CreatesCompanion") || clientmeta.HasTag(gem.ID, "Companion") {
			bonus = 30
		}
		local.Add("SpiritEfficiency", modifier.More, bonus, "tree.companions")
	}
	if local.Resolve("SceptreTalisman", nil).Known && !clientmeta.HasTag(gem.ID, "Minion") {
		local.Add("SpiritEfficiency", modifier.More, -50, "tree.talisman")
	}
	if gem.Quality > 0 && costs.Resolve("SpiritCost", nil).Base > 0 && !costs.Resolve("LifePerSpirit", nil).Known {
		if bonus := reservationFactor(gem.ID) * float64(gem.Quality) / 1000; bonus != 0 {
			local.Add("SpiritEfficiency", modifier.Increase, bonus, source+".quality")
			r.Stats[fmt.Sprintf("Group%dReservationQualityPct", index)] = bonus
		}
	}
	return local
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

func variableReservation(r *calculation.Result, rule resource.Rule, source string) bool {
	if rule.FreeMinions > 0 {
		warn(r, source, fmt.Sprintf("Бесплатных приспешников — %d. Резерв остальных задайте в условиях расчёта.", rule.FreeMinions))
		return true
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
