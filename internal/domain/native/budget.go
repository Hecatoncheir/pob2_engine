package native

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Очки наборов входят в общий запас. Расход двух вариантов перекрывается.
type Rewards struct {
	Passives int `json:"passives"`
	Weapon   int `json:"weapon"`
	Trials   int `json:"trials"`
}

type Budget struct {
	Used      [4]int   `json:"used"`
	Limits    [4]int   `json:"limits"`
	Remaining [4]int   `json:"remaining"`
	Excess    [4]int   `json:"excess"`
	Warnings  []string `json:"warnings,omitempty"`
}

func PointBudget(level int, rewards Rewards, used [4]int, mods modifier.List) (Budget, error) {
	return BudgetWithThird(level, rewards, used, 0, mods)
}

func BudgetWithThird(level int, rewards Rewards, used [4]int, third int, mods modifier.List) (Budget, error) {
	if rewards.Passives < 0 || rewards.Passives > 1000 || rewards.Weapon < 0 || rewards.Weapon > 1000 || rewards.Trials < 0 || rewards.Trials > clientmeta.Trials() {
		return Budget{}, fmt.Errorf("нужны неотрицательные награды до 1000 очков и от 0 до %d испытаний", clientmeta.Trials())
	}
	total := max(0, level-1) + rewards.Passives + rewards.Weapon + int(mods.Resolve("PassiveBonus", nil).Base)
	separate := min(rewards.Weapon+int(mods.Resolve("WeaponConverted", nil).Base), max(0, total-used[0]))
	common := max(0, total-max(used[1], used[2], third))
	b := Budget{Used: used, Limits: [4]int{common, separate, separate, rewards.Trials * clientmeta.PerTrial()}}
	labels := [4]string{"Общие пассивы", "Набор I", "Набор II", "Восхождение"}
	for i, n := range used {
		b.Remaining[i] = max(0, b.Limits[i]-n)
		b.Excess[i] = max(0, n-b.Limits[i])
		if b.Excess[i] > 0 {
			b.Warnings = append(b.Warnings, fmt.Sprintf("%s — потрачено %d из %d, превышение %d.", labels[i], n, b.Limits[i], b.Excess[i]))
		}
	}
	return b, nil
}
