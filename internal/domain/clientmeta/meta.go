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

type Variant struct {
	Label, Effect string
	Damage        map[int][]any
}

func Variants(id string) map[int]Variant { return data.Variants[id] }

//go:embed client.json
var packed []byte

var data struct {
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
