package clientmeta

import "testing"

func TestBoltTables(t *testing.T) {
	for _, name := range []string{"ExplosiveShot", "GlacialBolt"} {
		id := "Metadata/Items/Gem/SkillGem" + name
		a, ok := Ammo(id)
		if !ok || !a.Load.Has("base_deal_no_damage") || len(Attacks(id)) != 2 {
			t.Fatal(id)
		}
		for level := 1; level <= 40; level++ {
			if Level(id, level).Mana <= 0 || Attacks(id)[0].Damage[level] <= 0 || Attacks(id)[1].Damage[level] <= 0 {
				t.Fatalf("%s, уровень %d", id, level)
			}
		}
	}
	if _, ok := Ammo("Metadata/Items/Gem/SkillGemRapidShot"); ok {
		t.Fatal("Непроверенный тип боеприпаса")
	}
	if ReloadSeconds("Metadata/Items/Weapons/TwoHandWeapons/Crossbows/FourCrossbow14Endgame") != 0 {
		t.Fatal("Нулевое время недоступной зарядки")
	}
}
