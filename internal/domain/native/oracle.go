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
