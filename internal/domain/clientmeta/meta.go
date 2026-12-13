// Package clientmeta хранит проверенные параметры клиента, общие для плана и мастерской.
package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

type Item struct {
	ID       string
	Requires [3]int
	Weapon   [4]int
}

type Attack struct {
	Label, Effect, Weapon, Element string
	Conversion, Speed              float64
	Shield                         map[int][5]int
	Damage                         map[int]int
}

func Attacks(id string) []Attack              { return data.Attacks[id] }
func CritChance(id string, level int) float64 { return float64(data.Crit[id][level]) / 100 }
func CritBonus() float64                      { return data.CritBonus }

type SkillLevel struct {
	Mana                                 int
	Cooldown, AddedTime, Speed, BaseTime float64
}

func Level(id string, level int) SkillLevel {
	raw, ok := data.Levels[id][level]
	if !ok {
		return SkillLevel{Mana: -1}
	}
	return SkillLevel{Mana: raw[0], Cooldown: float64(raw[1]) / 1000, AddedTime: float64(raw[2]) / 1000, Speed: float64(raw[3]), BaseTime: float64(raw[4]) / 1000}
}

type Ongoing struct {
	Kind            string
	Duration, Limit float64
	Values          map[int]float64
}

func OngoingEffect(id string) Ongoing { return data.Ongoing[id] }

type Variant struct {
	Label, Effect string
	Damage        map[int][]any
}

func Variants(id string) map[int]Variant { return data.Variants[id] }

//go:embed client.json
var packed []byte

var data struct {
	Build, League    string
	Levels           map[string]map[int][5]int
	Supports         map[string]Support
	Ongoing          map[string]Ongoing
	Tags             map[string][]string
	Crit             map[string]map[int]int
	CritBonus        float64
	Attacks          map[string][]Attack
	Variants         map[string]map[int]Variant
	Catalog          string
	Items            []Item
	Casts            map[string]int
	Evasion          float64
	Trials, PerTrial int
}

func init() {
	if err := json.Unmarshal(packed, &data); err != nil {
		panic(err)
	}
}

func ClientBuild() string           { return data.Build }
func League() string                { return data.League }
func SHA256() string                { return fmt.Sprintf("%x", sha256.Sum256(packed)) }
func Evasion() float64              { return data.Evasion }
func Trials() int                   { return data.Trials }
func PerTrial() int                 { return data.PerTrial }
func CastSeconds(id string) float64 { return float64(data.Casts[id]) / 1000 }
func Items(hash string, count int) ([]Item, error) {
	if hash != data.Catalog || count != len(data.Items) {
		return nil, fmt.Errorf("каталог не совпадает с параметрами предметов клиента")
	}
	return data.Items, nil
}

// SkillParameters включает все уровни, включая не выбранные в текущей сборке.
func SkillParameters(id string) []any {
	return []any{data.Levels[id], data.Crit[id], data.Casts[id], data.Attacks[id], data.Variants[id], data.Supports[id], data.Tags[id], data.Ongoing[id]}
}
