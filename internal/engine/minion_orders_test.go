package engine

import "testing"

func TestOrderRequiresCompanion(t *testing.T) {
	for _, name := range []string{
		"WaterDjinnGroundBurst", "WaterDjinnESRecharge", "WaterDjinnOasis",
		"FireDjinnFlameRunes", "FireDjinnMeteor", "FireDjinnMassFusillade",
		"SandExplodeTeleport", "SandDaggerSlam",
		"SquireLeapSlam", "SquireShieldWall", "SquireWarcry",
	} {
		t.Run(name, func(t *testing.T) {
			row := terrainExample{Weapon: "mace", Skills: []string{"Gem/SkillGemAscendancyCommand" + name}, Config: map[string]string{"commandMinionAbsent": "true", "enemyOnChilledGround": "true"}}
			r := row.run(t, 10)
			requireNoGemLimit(t, r)
			checkValues(t, r, map[string]float64{"Group1OrderCompleted": 0, "Group1Uses": 0, "RotationManaSpent": 0, "FullDPS": 0})
		})
	}
}
