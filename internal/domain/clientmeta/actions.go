package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed actions.json
var actionsRaw []byte

// Цепочки одного камня могут быть альтернативами. Связь задаёт клиент,
// а условие запуска проверяет исполнитель конкретного действия.
type Chain struct {
	Categories []int
	Unused     bool
	Root       Action
	Linked     []Action
}

type Action struct {
	Kind     string
	ID       string
	Tags     []string
	Parts    []Part
	Cooldown map[int][2]int
	Quality  map[string]float64
}

type Part struct {
	Base     map[int]map[string]float64
	Critical map[int]float64
	ID       string
	Flags    []string
	Stats    map[string]float64
	Damage   map[int]float64
	Values   map[int]map[string]float64
}

// Значение уровня имеет приоритет даже при явном нуле. Одноимённые
// параметры разных столбцов одного уровня не складываем дважды.
func (p Part) Value(level int, key string) float64 {
	if v, ok := p.Values[level][key]; ok {
		return v
	}
	if v, ok := p.Base[level][key]; ok {
		return v
	}
	return p.Stats[key]
}

func (a Action) QualityBonus(quality int, key string) float64 {
	return a.Quality[key] * float64(quality) / 1000
}

type HazardRules struct {
	ArmourBreakSeconds, NormalBreakMultiplier, MagicBreakMultiplier float64
	BrokenArmourPct, SunderedArmourPct                              float64
	PrimedFreeze                                                    [4]float64
	DazeSeconds                                                     float64
	Presence, ElectrocuteSeconds, ImpalePct, ImpalePoisonPct        float64
	ImpaleLimit                                                     int
	Sight, Maim                                                     [3]float64
	AdditionalUses                                                  [2]int
	Cull                                                            [4]float64
}

var hazardRules HazardRules

func Hazards() HazardRules { return hazardRules }

var graph map[string][]Chain

func loadActions() map[string][]Chain {
	var db struct {
		Hazards HazardRules
		Build   string
		Actions map[string][]Chain
	}
	if err := json.Unmarshal(actionsRaw, &db); err != nil {
		panic(err)
	}
	if db.Build != data.Build || len(db.Actions) == 0 {
		panic("Версия действий не совпадает с версией клиента")
	}
	if db.Hazards.Presence <= 0 || db.Hazards.ImpaleLimit <= 0 {
		panic("Неполные правила ловушек")
	}
	if db.Hazards.BrokenArmourPct <= 0 || db.Hazards.SunderedArmourPct <= 0 {
		panic("Неполные правила разрушения брони")
	}
	if db.Hazards.ArmourBreakSeconds <= 0 || db.Hazards.NormalBreakMultiplier <= 0 || db.Hazards.MagicBreakMultiplier <= 0 {
		panic("Неполные параметры разрушения брони")
	}
	hazardRules = db.Hazards
	return db.Actions
}

func ActionSHA256() string           { return fmt.Sprintf("%x", sha256.Sum256(actionsRaw)) }
func Actions(id string) []Chain      { return graph[id] }
func (a Action) Has(tag string) bool { return slices.Contains(a.Tags, tag) }
func (p Part) Has(flag string) bool  { return slices.Contains(p.Flags, flag) }

// Для автоматического расчёта нужна однозначная связь. Соседние строки
// таблицы, названия камней и порядок в каталоге не используются.
func LinkedAttack(id string) (Action, Action, bool) {
	chains := Actions(id)
	if len(chains) != 1 {
		return Action{}, Action{}, false
	}
	c := chains[0]
	if len(c.Root.Parts) == 0 {
		return Action{}, Action{}, false
	}
	if c.Root.Parts[0].Has("skill_is_triggered_when_your_hazard_triggers") && c.Root.Has("Attack") && c.Root.Has("Hit") {
		return c.Root, c.Root, true
	}
	if c.Root.ID == "ReleaseToxinsPlayer" && c.Root.Has("InbuiltTrigger") && len(c.Root.Parts) == 2 &&
		c.Root.Parts[0].Has("skill_is_triggered_before_trap_from_same_weapon_set") &&
		c.Root.Parts[1].ID == "ReleaseToxinsGasExplosionPlayer" {
		return c.Root, c.Root, true
	}
	if c.Root.ID == "TrapConduitBeamPlayer" && c.Root.Has("InbuiltTrigger") && len(c.Root.Parts) == 1 &&
		c.Root.Parts[0].Has("skill_is_triggered_after_trap_from_same_weapon_set") {
		return c.Root, c.Root, true
	}
	var hit Action
	if c.Root.Has("ThrowsTrap") && c.Root.Parts[0].Has("base_deal_no_damage") {
		for _, a := range c.Linked {
			if !a.Has("TriggeredByTrap") || !a.Has("Attack") || !a.Has("Hit") {
				continue
			}
			if hit.ID != "" {
				return Action{}, Action{}, false
			}
			hit = a
		}
	}
	return c.Root, hit, len(hit.Parts) > 0
}
