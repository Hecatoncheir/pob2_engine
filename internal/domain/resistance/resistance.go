// Package resistance рассчитывает сопротивления персонажа для выбранной области.
package resistance

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Снимок клиента собирает tool/client_resistances.py.
//
//go:embed client.json
var packed []byte

var client struct {
	Build       string
	Base, Limit float64
	Penalties   []float64
	Properties  map[string][]string
}

func init() {
	if err := json.Unmarshal(packed, &client); err != nil {
		panic(err)
	}
}

func ClientBuild() string { return client.Build }

func SHA256() string { return fmt.Sprintf("%x", sha256.Sum256(packed)) }

// Property распознаёт только целую строку свойства после числа со знаком.
func Property(text string, value float64, source string) modifier.List {
	var mods modifier.List
	for _, stat := range client.Properties[text] {
		mods.Add(stat, modifier.Base, value, source)
	}
	return mods
}

type Values struct {
	Fire      int `json:"fire"`
	Cold      int `json:"cold"`
	Lightning int `json:"lightning"`
	Chaos     int `json:"chaos"`
}

var names = [...]string{"FireResist", "ColdResist", "LightningResist", "ChaosResist"}

func (v Values) AddTo(mods *modifier.List, suffix, source string) error {
	for i, value := range [...]int{v.Fire, v.Cold, v.Lightning, v.Chaos} {
		if value < -1e9 || value > 1e9 {
			return fmt.Errorf("изменение сопротивления или его предела должно быть от −10⁹ до 10⁹")
		}
		if value != 0 {
			mods.Add(names[i]+suffix, modifier.Base, float64(value), source)
		}
	}
	return nil
}

// Calculate добавляет в журнал исходные пределы и штрафы области.
// Сумму до штрафа и значение без ограничения сохраняем для сравнения сборок.
func Calculate(areaLevel int, mods *modifier.List) (map[string]float64, error) {
	if areaLevel < 1 || areaLevel > len(client.Penalties) {
		return nil, fmt.Errorf("уровень области должен быть от 1 до %d", len(client.Penalties))
	}
	if mods.Resolve("ShareMaximumFire", nil).Known {
		for _, m := range *mods {
			if m.Stat == "FireResistMax" {
				mods.Add("ColdResistMax", m.Kind, m.Value, m.Source+".fire")
				mods.Add("LightningResistMax", m.Kind, m.Value, m.Source+".fire")
			}
		}
	}
	// Копируем только модификаторы. Штраф области и пределы сюда не входят.
	if share := mods.Resolve("ShareFireResist", nil).Base; share > 0 {
		for _, m := range *mods {
			if m.Stat == "FireResist" && m.Kind == modifier.Base {
				part := math.Trunc(m.Value * share / 100)
				mods.Add("ColdResist", modifier.Base, part, m.Source+".fire")
				mods.Add("LightningResist", modifier.Base, part, m.Source+".fire")
			}
		}
	}
	stats := map[string]float64{"AreaLevel": float64(areaLevel)}
	source := fmt.Sprintf("client.area.%d", areaLevel)
	for _, key := range names {
		penalty := client.Penalties[areaLevel-1]
		if key == "ChaosResist" {
			penalty = 0
		}
		mods.Add(key+"Penalty", modifier.Base, penalty, source)
		mods.Add(key+"Max", modifier.Base, client.Base, "client.character")
		total := mods.Resolve(key, nil).Apply(0, modifier.Exact)
		uncapped := rules.Number("resistance_raw", total, penalty)
		limit := rules.Number("capped", mods.Resolve(key+"Max", nil).Apply(0, modifier.Exact), client.Limit)
		stats[key+"Total"] = total
		stats[key+"Penalty"] = penalty
		stats[key+"Uncapped"] = uncapped
		stats[key+"Max"] = limit
		stats[key] = rules.Number("capped", uncapped, limit)
		stats[key+"OverCap"] = rules.Number("excess", uncapped, limit)
	}
	return stats, nil
}

// LeagueParameters показывает только те уровни области, где меняется штраф.
func LeagueParameters() (string, []string) {
	c := client
	c.Build = ""
	data, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	lines := []string{fmt.Sprintf("Базовый максимум %g%%, предел %g%%", c.Base, c.Limit)}
	for i, value := range c.Penalties {
		if i == 0 || value != c.Penalties[i-1] {
			lines = append(lines, fmt.Sprintf("С уровня области %d — штраф к сопротивлениям стихиям %g%%", i+1, value))
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), lines
}
