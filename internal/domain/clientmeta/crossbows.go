package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed crossbows.json
var boltData []byte

type Ammunition struct {
	Load         Part
	Shot         Action
	QualityBolts float64
}

var ammo = map[string]Ammunition{}
var bolts struct {
	Build    string
	ReloadMS map[string]float64
	Levels   map[string]map[int][5]int
}

func BoltSHA256() string                { return fmt.Sprintf("%x", sha256.Sum256(boltData)) }
func ReloadSeconds(id string) float64   { return bolts.ReloadMS[id] / 1000 }
func Ammo(id string) (Ammunition, bool) { a, ok := ammo[id]; return a, ok }

func loadBolts() {
	if err := json.Unmarshal(boltData, &bolts); err != nil {
		panic(err)
	}
	if bolts.Build != data.Build || len(bolts.ReloadMS) == 0 {
		panic("Версия самострелов не совпадает с версией клиента")
	}
	for id, chains := range graph {
		if len(chains) != 1 || !chains[0].Root.Has("CrossbowAmmoSkill") {
			continue
		}
		registerBolt(id, chains[0])
	}
}

// Выбор боеприпаса сам по себе не наносит урона. Скорость и стоимость
// берём у выстрела, вместимость и время зарядки — у родительского действия.
func registerBolt(id string, chain Chain) {
	if len(chain.Root.Parts) != 1 || len(chain.Linked) != 1 {
		return
	}
	shot := chain.Linked[0]
	if !shot.Has("CrossbowSkill") || !shot.Has("Hit") || len(shot.Parts) < 2 {
		return
	}
	var element, label string
	switch shot.ID {
	case "ExplosiveShotPlayer":
		element, label = "fire", "Взрыв"
	case "GlacialBoltPlayer":
		element, label = "cold", "Взрыв кристалла"
	default:
		return
	}
	load := chain.Root.Parts[0]
	if !load.Has("base_deal_no_damage") || load.Stats["base_number_of_crossbow_bolts"] < 1 || len(bolts.Levels[shot.ID]) == 0 {
		panic("Неполные параметры боеприпаса " + id)
	}
	ammo[id] = Ammunition{Load: load, Shot: shot, QualityBolts: chain.Root.Quality["base_number_of_crossbow_bolts"]}
	data.Levels[id] = bolts.Levels[shot.ID]
	data.Attacks[id] = []Attack{boltPart(shot, 0, element, "Болт"), boltPart(shot, 1, element, label)}
}

func boltPart(shot Action, index int, element, label string) Attack {
	p := shot.Parts[index]
	key := "active_skill_base_physical_damage_%_to_convert_to_" + element
	conversion := p.Stats[key]
	if index > 0 {
		conversion += shot.Parts[0].Stats[key]
	}
	// У взрыва огненного болта нет отдельной шкалы урона. У кристалла она своя.
	scales := p.Damage
	if p.ID == "ExplosiveShotExplosionPlayer" {
		scales = shot.Parts[0].Damage
	}
	damage := make(map[int]int, len(scales))
	for level, v := range scales {
		damage[level] = int(v)
	}
	return Attack{Label: label, Effect: p.ID, Weapon: "crossbow", Element: element, Conversion: min(100, conversion), Damage: damage}
}
