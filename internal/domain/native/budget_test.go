package native

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestBudget(t *testing.T) {
	for _, tc := range []struct {
		level                int
		rewards              Rewards
		used, limits, excess [4]int
	}{
		{1, Rewards{}, [4]int{23, 0, 0, 0}, [4]int{}, [4]int{23, 0, 0, 0}},
		{100, Rewards{Weapon: 24, Trials: 4}, [4]int{99, 24, 24, 8}, [4]int{99, 24, 24, 8}, [4]int{}},
		{22, Rewards{Weapon: 4, Trials: 1}, [4]int{23, 2, 1, 3}, [4]int{23, 2, 2, 2}, [4]int{0, 0, 0, 1}},
		{22, Rewards{Passives: 3, Weapon: 2}, [4]int{1, 2, 4, 0}, [4]int{22, 2, 2, 0}, [4]int{0, 0, 2, 0}},
	} {
		b, err := PointBudget(tc.level, tc.rewards, tc.used, nil)
		if err != nil || b.Limits != tc.limits || b.Excess != tc.excess {
			t.Fatal(tc, b, err)
		}
	}
}

func TestPointConversion(t *testing.T) {
	var mods modifier.List
	mods.Add("PassiveBonus", modifier.Base, 2, "tree")
	mods.Add("WeaponConverted", modifier.Base, 6, "tree")
	b, err := PointBudget(21, Rewards{Weapon: 2}, [4]int{16, 8, 7, 0}, mods)
	if err != nil || b.Remaining != [4]int{0, 0, 1, 0} {
		t.Fatal(b, err)
	}
	if _, err := PointBudget(20, Rewards{Trials: 5}, [4]int{}, nil); err == nil {
		t.Fatal("принята пятая пара")
	}
}
