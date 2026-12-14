package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

type Monster struct {
	Name, RU, Kind string
	Mods           []string
}

type ResistanceBands map[string][][2]int

type EncounterData struct {
	Build            string
	ReferenceCurves  map[string][]float64
	BossThresholdPct map[int]float64
	Armour           []float64
	Monsters         map[string]Monster
	Maps, MapBosses  map[int][2]float64
	Electrocution    map[string]float64
	Resistances      map[string][]ResistanceBands
}

//go:embed encounters.json
var encounterBytes []byte
var opponents EncounterData

func loadOpponents() {
	if err := json.Unmarshal(encounterBytes, &opponents); err != nil {
		panic(err)
	}
	for _, k := range []string{"20", "48", "52"} {
		if len(opponents.ReferenceCurves[k]) != 100 {
			panic("неполная шкала уровня противника")
		}
	}
	if opponents.Electrocution["ElectrocuteDamageScale"] <= 0 {
		panic("неверный коэффициент электризации")
	}
	if opponents.Build != ClientBuild() || len(opponents.Armour) != 100 || len(opponents.Monsters) == 0 {
		panic("неверные данные противников")
	}
}
func EncounterSHA256() string  { return fmt.Sprintf("%x", sha256.Sum256(encounterBytes)) }
func Opponents() EncounterData { return opponents }
