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
	if _, ok := Ammo("Metadata/Items/Gem/SkillGemHailstormRounds"); !ok {
		t.Fatal("Нет пассивного запаса")
	}
	if ReloadSeconds("Metadata/Items/Weapons/TwoHandWeapons/Crossbows/FourCrossbow14Endgame") != 0 {
		t.Fatal("Нулевое время недоступной зарядки")
	}
}

func TestRangedLevels(t *testing.T) {
	for name, count := range map[string]int{"ArmourPiercingRounds": 1, "RapidShot": 1, "IceShards": 2, "ClusterGrenade": 2, "ExplosiveGrenade": 1, "ShockburstRounds": 1, "GalvanicShards": 2} {
		id := "Metadata/Items/Gem/SkillGem" + name
		if len(Attacks(id)) != count {
			t.Errorf("%s, частей %d", id, len(Attacks(id)))
		}
	}
}

func TestAmmoLevels(t *testing.T) {
	for id, a := range ammo {
		if a.Shot.ID == "CrossbowRequiemPlayer" {
			if !a.Load.Has("crossbow_ammo_has_no_ammo") || a.Count(1) != 0 {
				t.Fatal(id)
			}
			continue
		}
		checkAmmoLevels(t, id, a)
	}
}

func checkAmmoLevels(t *testing.T, id string, a Ammunition) {
	t.Helper()
	for level := 1; level <= 40; level++ {
		if a.Count(level) <= 0 || Level(id, level).Mana < 0 {
			t.Errorf("%s, уровень %d", id, level)
			return
		}

	}
}

func TestGrenadeLevels(t *testing.T) {
	for id := range grenades {
		for _, part := range Attacks(id) {
			if part.Damage[15] <= 0 || Level(id, 15).Cooldown <= 0 {
				t.Errorf("%s, часть %s", id, part.Effect)
			}
		}
	}
}

func TestBoltManaPatch101(t *testing.T) {
	// У GGG камень GalvanicShards выпускает ShockburstShardsPlayer, а ShockburstRounds — GalvanicRoundsPlayer.
	for name, want := range map[string]int{
		"ArmourPiercingRounds": 7, "FragmentationRounds": 42, "GalvanicShards": 35,
		"IceShards": 6, "RapidShot": 5, "ShockburstRounds": 7,
	} {
		id := "Metadata/Items/Gem/SkillGem" + name
		if got := Level(id, 20).Mana; got != want {
			t.Errorf("%s, уровень 20: расход маны %v, ожидалось %d", name, got, want)
		}
	}
}
