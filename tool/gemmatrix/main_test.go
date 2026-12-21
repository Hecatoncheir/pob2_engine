package main

import (
	"slices"
	"testing"
)

func TestMatrix(t *testing.T) {
	const fireball = "Metadata/Items/Gem/SkillGemFireball"
	const unleash = "Metadata/Items/Gems/SupportGemUnleash"
	rows, err := matrix([]gem{{ID: unleash, Support: true}, {ID: fireball}})
	if err != nil || !slices.Equal(rows[unleash].Eligible, []string{fireball}) || !slices.Contains(rows[fireball].Tags, "Spell") {
		t.Fatalf("Матрица %v, ошибка %v", rows, err)
	}
	for _, g := range [][]gem{{{ID: fireball}, {ID: fireball}}, {{ID: "unknown", Support: true}}, {{}}} {
		if _, err := matrix(g); err == nil {
			t.Errorf("Некорректный вход принят %v", g)
		}
	}
}

func TestRetiredGemMatrix(t *testing.T) {
	const retired = "Metadata/Items/Gems/SkillGemRefutation"
	const pin = "Metadata/Items/Gems/SupportGemPin"
	const old = pin + "Three"
	rows, err := matrix([]gem{{ID: retired}, {ID: pin, Support: true}, {ID: old, Support: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || len(rows[pin].Eligible) != 0 || len(rows[old].Effects) != 0 {
		t.Fatal("Недоступные записи должны сохраняться только для проверки")
	}
}
