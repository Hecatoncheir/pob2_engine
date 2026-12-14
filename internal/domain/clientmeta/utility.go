package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed utility.json
var utilityData []byte

var utilityRows = sync.OnceValue(func() map[string]map[int]float64 {
	var p struct {
		Build  string
		Values map[string]map[int]float64
	}
	if err := json.Unmarshal(utilityData, &p); err != nil {
		panic(err)
	}
	if p.Build != ClientBuild() {
		panic("Неверная версия шкал вспомогательных умений")
	}
	return p.Values
})

func UtilityValue(action string, level int) float64 { return utilityRows()[action][level] }
func UtilitySHA256() string                         { return fmt.Sprintf("%x", sha256.Sum256(utilityData)) }
