// Команда gemmatrix строит матрицу совместимости для проверок через MCP.
// Используется тот же фильтр GGG, что и при подборе поддержки в мастерской.
package main

import (
	"encoding/json"
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
	"os"
	"slices"
)

type gem struct {
	ID      string
	Support bool
	Damage  map[int][]any
}

type profile struct {
	Weapon   string   `json:"weapon,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Damage   bool     `json:"damage,omitempty"`
	Effects  []string `json:"effects,omitempty"`
	Eligible []string `json:"eligible,omitempty"`
}

func active(g gem) profile {
	p := profile{Damage: len(g.Damage) > 0}
	if a := clientmeta.Attacks(g.ID); len(a) > 0 {
		p.Weapon = a[0].Weapon
		p.Damage = true
	}
	for _, c := range clientmeta.Actions(g.ID) {
		p.Tags = append(p.Tags, c.Root.Tags...)
	}
	slices.Sort(p.Tags)
	p.Tags = slices.Compact(p.Tags)
	return p
}

func support(id string, skills []string) (profile, error) {
	if gamedata.UnobtainableReason(id) != "" {
		return profile{}, nil
	}
	s, ok := clientmeta.SupportFor(id)
	if !ok {
		return profile{}, fmt.Errorf("нет правила для %s", id)
	}
	var p profile
	for k := range s.Effects {
		p.Effects = append(p.Effects, k)
	}
	slices.Sort(p.Effects)
	for _, skill := range skills {
		if s.Matches(skill) {
			p.Eligible = append(p.Eligible, skill)
		}
	}
	return p, nil
}

func matrix(gems []gem) (map[string]profile, error) {
	rows := make(map[string]profile, len(gems))
	var skills, supports []string
	for _, g := range gems {
		if _, ok := rows[g.ID]; ok || g.ID == "" {
			return nil, fmt.Errorf("неверный или повторный идентификатор %q", g.ID)
		}
		rows[g.ID] = profile{}
		if g.Support {
			supports = append(supports, g.ID)
			continue
		}
		rows[g.ID] = active(g)
		if gamedata.UnobtainableReason(g.ID) == "" {
			skills = append(skills, g.ID)
		}
	}
	slices.Sort(skills)
	for _, id := range supports {
		p, err := support(id, skills)
		if err != nil {
			return nil, err
		}
		rows[id] = p
	}
	return rows, nil
}

func run() error {
	var c struct{ Gems []gem }
	if err := json.NewDecoder(os.Stdin).Decode(&c); err != nil {
		return err
	}
	rows, err := matrix(c.Gems)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(rows)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
