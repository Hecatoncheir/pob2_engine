package native

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
)

// Снимок только для сравнения и сопоставления ID. В расчёте всегда работает official.
//
//go:embed previous.json.gz
var previous []byte

func CurrentVersion() string {
	t, err := official()
	if err != nil {
		panic(err)
	}
	return t.Version
}

func LeagueTree(archive bool) (league.Catalog, error) {
	t, err := official()
	if archive {
		t, err = unpackTree(previous)
	}
	if err != nil {
		return league.Catalog{}, err
	}
	c := league.Catalog{Nodes: league.Entries{}, Classes: league.Entries{}, Ascendancies: league.Entries{}, Overrides: league.Entries{}}
	c.Version.Tree = t.Version
	for k, n := range t.Nodes {
		if _, exists := c.Nodes[n.ID]; exists || n.ID == "" {
			return c, fmt.Errorf("неоднозначный ID GGG %q", n.ID)
		}
		c.Nodes[n.ID] = t.entry(k, n)
	}
	t.classEntries(c)
	return c, nil
}

func (t *tree) classEntries(c league.Catalog) {
	for name, ch := range t.Classes {
		start := t.Nodes[ch.Start].ID
		stats := fmt.Sprintf("Сила %g, ловкость %g, интеллект %g", ch.Strength, ch.Dexterity, ch.Intelligence)
		c.Classes[name] = league.Entry{Name: name, Index: ch.ID, Effects: league.Hash(ch.Attributes), Links: start, Details: []string{stats, "Старт — " + start}}
		t.overrides(c.Overrides, name, ch.Overrides)
		for i, b := range ch.Branches {
			if b.Start == 0 {
				continue
			}
			key := name + "/" + b.Name
			c.Ascendancies[key] = league.Entry{Name: b.Name, Index: i + 1, Kind: b.ID, Links: t.Nodes[b.Start].ID, Details: []string{"Старт — " + t.Nodes[b.Start].ID}}
			t.overrides(c.Overrides, key, b.Overrides)
		}
	}
}

func (t *tree) entry(k int, n vertex) league.Entry {
	links := make([]string, 0, len(n.Edges))
	for _, edge := range n.Edges {
		links = append(links, t.Nodes[edge].ID)
	}
	slices.Sort(links)
	effects := league.Hash([]any{n.Stats, n.Lines, n.Unknown, n.Free, n.Locked, t.Nodes[n.Parent].ID})
	if n.QuestFlag != "" {
		effects = league.Hash([]string{effects, n.QuestFlag})
	}
	if len(n.Requires) > 0 {
		effects = league.Hash([]any{effects, n.Requires})
	}
	return league.Entry{Index: k, Name: n.Name, Description: n.Lines, Kind: n.Kind + "/" + n.Branch, Effects: effects, Links: league.Hash(links), Details: []string{"Связи — " + strings.Join(links, ", ")}}
}

func (t *tree) overrides(out league.Entries, scope string, values map[int]passive) {
	for pos, n := range values {
		out[scope+"/"+t.Nodes[pos].ID] = league.Entry{Name: n.Name, Description: n.Lines, Kind: n.ID, Effects: league.Hash([]any{n.Stats, n.Lines, n.Unknown})}
	}
}

func TreeDigest() string { return fmt.Sprintf("%x", sha256.Sum256(packed)) }

// OracleDigest учитывает дополнительный граф, не меняя отпечаток старых выпусков.
func OracleDigest() string { return fmt.Sprintf("%x", sha256.Sum256(packedOracle)) }
