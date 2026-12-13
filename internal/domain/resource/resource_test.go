package resource

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestClientReservations(t *testing.T) {
	if client.Build != "27353744" || len(client.Reservation) != 123 {
		t.Fatal("изменился снимок клиента")
	}
	for _, tc := range []struct {
		id          string
		level, cost int
	}{
		{"SkillGemSkeletalArsonist", 1, 90}, {"SkillGemSkeletalArsonist", 10, 42}, {"SkillGemSkeletalArsonist", 20, 39},
		{"SkillGemHeraldOfAsh", 10, 30}, {"SupportGemClarity", 1, 10}, {"SkillGemFrostbolt", 10, 0},
	} {
		got, err := Reservation("Metadata/Items/Gems/"+tc.id, tc.level)
		if err != nil || got != tc.cost {
			t.Errorf("%+v — %d, %v", tc, got, err)
		}
	}
	if _, err := Reservation("Metadata/Items/Gems/SkillGemCastOnDeath", 1); err == nil {
		t.Fatal("нет строки уровня")
	}
}

func TestReservationRoundingAndDeficit(t *testing.T) {
	var mods modifier.List
	mods.Add("SpiritBonus", modifier.Base, 50, "item")
	mods.Add("SpiritEfficiency", modifier.Increase, 10, "tree")
	for _, source := range []string{"gem.1", "gem.2"} {
		cost := modifier.List{{Stat: "SpiritCost", Kind: modifier.Base, Value: 30, Source: source}}
		if err := (Rule{}).Reserve(&mods, cost, source); err != nil {
			t.Fatal(err)
		}
	}
	mods.Add("SpiritReserved", modifier.Base, 5, "config")
	pools, err := Calculate("Warrior", 1, 15, 7, &mods)
	if err != nil {
		t.Fatal(err)
	}
	if pools.Spirit != (Pool{Maximum: 50, Reserved: 61, Available: 0, Deficit: 11}) || len(pools.Warnings()) != 1 {
		t.Fatal(pools.Spirit, pools.Warnings())
	}
}

func TestAttributeAndPercentageOrder(t *testing.T) {
	var mods modifier.List
	mods.Add("LifeBonus", modifier.Base, 42, "item")
	mods.Add("Life", modifier.More, 15, "tree")
	mods.Add("Mana", modifier.Increase, 25, "item")
	mods.Add("ManaReserved", modifier.Base, 60, "config")
	pools, err := Calculate("Warrior", 1, 15, 7, &mods)
	if err != nil || pools.Life.Maximum != 115 || pools.Mana != (Pool{Maximum: 60, Reserved: 60}) || len(pools.Warnings()) != 0 {
		t.Fatal(pools, err)
	}
}
