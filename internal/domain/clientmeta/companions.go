package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
)

//go:embed companions.json
var companionData []byte

type Companion struct {
	Variety                      string
	DamagePct, AttackMS, CritPct float64
	Basic, Command               CreatureSkill
}

type CreatureSkill struct {
	ID                               string
	CastMS, CooldownMS, Attack, Crit float64
	Multipliers                      [3]float64
	Factors, Stats                   map[string]float64
}

var creatures struct {
	Leader map[string]CreatureSkill
	Build  string
	Scale  float64
	Actors map[string]Companion
	Orders map[string]Companion
	Packs  map[string]Companion
}

func loadCreatures() {
	if err := json.Unmarshal(companionData, &creatures); err != nil {
		panic(err)
	}
	if creatures.Build != data.Build || creatures.Scale <= 0 || len(creatures.Actors) == 0 {
		panic("Не совпадают данные действий приспешников")
	}
	for _, a := range creatures.Actors {
		if a.Command.ID == "" || a.DamagePct <= 0 {
			panic("Нет команды или множителя урона приспешника")
		}
	}
}

func LeaderSkill(id string) CreatureSkill { return creatures.Leader[id] }

func Pack(root string) (Companion, bool) { v, ok := creatures.Packs[root]; return v, ok }

func Order(root string) (Companion, bool) { v, ok := creatures.Orders[root]; return v, ok }

func CompanionSHA256() string                { return fmt.Sprintf("%x", sha256.Sum256(companionData)) }
func Creature(root string) (Companion, bool) { v, ok := creatures.Actors[root]; return v, ok }

// Таблица интерполяции 3 использует уровень существа. Округление
// происходит до усреднения, отдельно для каждой границы урона.
func (a CreatureSkill) Value(level int, key string) float64 {
	v, ok := a.Factors[key]
	if !ok {
		return a.Stats[key]
	}
	n := float64(level - 1)
	k := a.Multipliers
	return math.Round(creatures.Scale * k[0] * (1 + k[1]*n) * math.Pow(1+k[2], n) * v)
}
