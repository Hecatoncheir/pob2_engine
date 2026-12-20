package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed minion_supports.json
var minionSupportData []byte

var ignoredMinionTypes = func() []string {
	var ids []string
	if err := json.Unmarshal(minionSupportData, &ids); err != nil {
		panic(err)
	}
	return ids
}()

// Без типов приспешника поддержку можно поставить лишь на само умение призыва.
func IgnoresMinionTypes(id string) bool {
	_, found := slices.BinarySearch(ignoredMinionTypes, id)
	return found
}

func MinionSupportSHA256() string { return fmt.Sprintf("%x", sha256.Sum256(minionSupportData)) }
