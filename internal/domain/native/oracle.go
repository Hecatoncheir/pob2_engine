package native

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"maps"
	"slices"
	"sync"
)

const UnseenPath = 5571

//go:embed oracle.json.gz
var packedOracle []byte

// Базовое дерево и снимки лиги не меняются при выборе Оракула.
var oracleTree = sync.OnceValues(func() (*tree, error) {
	base, err := official()
	if err != nil {
		return nil, err
	}
	in, err := gzip.NewReader(bytes.NewReader(packedOracle))
	if err != nil {
		return nil, err
	}
	defer in.Close()
	var delta map[int]vertex
	if err := json.NewDecoder(in).Decode(&delta); err != nil {
		return nil, err
	}
	t := *base
	t.Nodes = maps.Clone(base.Nodes)
	normalizeVertices(delta)
	maps.Copy(t.Nodes, delta)
	return &t, nil
})

func characterTree(name string, asc int) (*tree, error) {
	if name == "Druid" && asc == 1 {
		return oracleTree()
	}
	return official()
}

func allocatedTree(name string, asc int, nodes []int) (*tree, error) {
	if slices.Contains(nodes, UnseenPath) {
		return characterTree(name, asc)
	}
	return official()
}

// PassiveJewelRadii, Medium, поле 16 в снимке 27353744.
// Привязка этого столбца к дереву PoE 2 пока оценочная.
const EntwinedRadius = 1500
const EntwinedRealities = 32905

// Обход начинается только от уже выделенного ключевого узла.
// Нельзя раскрыть новый радиус, просто пройдя через него при поиске пути.
func (t *tree) entwined(id int) []int {
	center := t.Nodes[id]
	if center.Kind != "Keystone" {
		return nil
	}
	var result []int
	for pos, n := range t.Nodes {
		if n.Locked || n.Branch != "" || t.starts[pos] || n.Kind == "Keystone" {
			continue
		}
		dx, dy := center.X-n.X, center.Y-n.Y
		if dx*dx+dy*dy <= EntwinedRadius*EntwinedRadius {
			result = append(result, pos)
		}
	}
	slices.Sort(result)
	return result
}

// Проверка связности после возврата очков использует тот же радиус, что и подсказка.
func WithEntwinedNeighbors(id int, oracle bool, neighbors []int) []int {
	load := official
	if oracle {
		load = oracleTree
	}
	t, err := load()
	if err != nil {
		return neighbors
	}
	extra := t.entwined(id)
	if len(extra) == 0 {
		return neighbors
	}
	return slices.Concat(neighbors, extra)
}
