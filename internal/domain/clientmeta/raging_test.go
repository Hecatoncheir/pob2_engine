package clientmeta

import "testing"

func TestRagingSpiritProfileFromClient(t *testing.T) {
	p := RagingSpirit()
	if p.MoveSpeed != 45 || p.AttackReach != 12 || p.Build != "27491293" || p.DamagePct != 70 || p.AttackMS != 1000 || p.AttackSpeedMore != 40 || p.Basic.ID != "MinionMeleeStep" || p.Basic.Attack != 10000 {
		t.Fatal("Изменились параметры атаки неистового духа", p)
	}
}
