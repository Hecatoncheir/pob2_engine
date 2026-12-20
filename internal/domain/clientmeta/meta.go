// Package clientmeta хранит проверенные параметры клиента, общие для плана и мастерской.
package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

type Item struct {
	RunicWard float64 `json:"runicWard,omitempty"`
	Block     float64 `json:"block,omitempty"`
	ID        string
	Requires  [3]int
	Weapon    [4]int
	ReloadMS  float64 `json:"reloadMS,omitempty"`
}

type Attack struct {
	Label, Effect, Weapon, Element string
	Conversion, Speed              float64
	SplitConversion                map[string]float64 `json:"-"`
	Shield                         map[int][5]int
	Damage                         map[int]int
}

// Вариант снаряда Falling Thunder задаёт поправки одной строкой.
// Для оценки берём шкалу основного удара и добавочную конверсию.
func Attacks(id string) []Attack {
	a := data.Attacks[id]
	if len(a) == 0 {
		return actionAttacks(id)
	}
	if len(a) != 2 || a[1].Effect != "FallingThunderProjectilePlayer" || len(a[1].Damage) != 1 {
		return a
	}
	projectile := a[1]
	projectile.Damage = a[0].Damage
	projectile.Conversion = min(100, a[0].Conversion+projectile.Conversion)
	return []Attack{a[0], projectile}
}
func CritChance(id string, level int) float64 {
	if v, ok := data.Crit[id][level]; ok {
		return float64(v) / 100
	}
	if a := Actions(id); len(a) == 1 && len(a[0].Root.Parts) > 0 && a[0].Root.Kind == "spell" {
		return a[0].Root.Parts[0].Critical[level] / 100
	}
	return 0
}
func CritBonus() float64 { return data.CritBonus }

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
	Durations       map[int]float64
	Kind            string
	Duration, Limit float64
	Values          map[int]float64
}

func OngoingEffect(id string) Ongoing { return data.Ongoing[id] }

type Variant struct {
	Label, Effect string
	Damage        map[int][]any
}

func Variants(id string) map[int]Variant {
	switch id {
	case "Metadata/Items/Gems/SkillGemGalvanicField":
		return twoPartSpellVariants(id, "Усиление", "Сфера", "lightning")
	case "Metadata/Items/Gems/SkillGemFungalTerrain":
		return twoPartSpellVariants(id, "Посадка", "Взрыв", "physical")
	}
	return data.Variants[id]
}

func twoPartSpellVariants(id, first, second, element string) map[int]Variant {
	chains := Actions(id)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 2 {
		return nil
	}
	placement, hit := chains[0].Root.Parts[0], chains[0].Root.Parts[1]
	damage := make(map[int][]any, len(hit.Base))
	for level := range hit.Base {
		lo := hit.Value(level, "spell_minimum_base_"+element+"_damage")
		hi := hit.Value(level, "spell_maximum_base_"+element+"_damage")
		if lo > 0 && hi >= lo {
			damage[level] = []any{element, lo, hi}
		}
	}
	return map[int]Variant{
		1: {Label: first, Effect: placement.ID},
		2: {Label: second, Effect: hit.ID, Damage: damage},
	}
}

// CharacterRates сохраняет единицы исходных полей Character.ot и KeywordPopups.
type CharacterRates struct {
	ShieldDelaySeconds                     float64
	ManaPerMinutePct, ShieldPerMinutePct   float64
	AccuracyPerLevel, AccuracyPerDexterity float64
}

func Rates() CharacterRates { return data.CharacterRates }

//go:embed client.json
var packed []byte

type HitDefence struct {
	BlockLimit, ChaosShieldCost float64
}

func Defence() HitDefence { return data.HitDefence }

type AilmentRules struct {
	FreezeSeconds, FlammabilitySeconds         float64
	BleedPct, BleedSeconds, MovingBonus        float64
	IgnitePct, IgniteSeconds, FlammabilityStep float64
	PoisonPct, PoisonSeconds                   float64
	ShockPct, ShockSeconds, ShockStep          float64
	WitherPct, WitherLimit                     float64
}
type SkillOffence struct {
	ShockChance, IgniteMagnitude float64
	ShockMagnitude               float64
	Quality                      map[string]float64
}

func Ailments() AilmentRules         { return data.Ailments }
func Offence(id string) SkillOffence { return data.Offence[id] }

var data struct {
	Minions          map[string]Minion
	Triggers         map[string]Trigger
	RecoveryRules    RecoveryRules
	ChargeSkills     map[string]ChargeSkill
	SummonRules      SummonRules
	Ailments         AilmentRules
	Offence          map[string]SkillOffence
	HitDefence       HitDefence
	CombatRatings    CombatRatings
	Build, League    string
	CharacterRates   CharacterRates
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
	lightningSupports(data.Supports)
	loadOpponents()
	graph = loadActions()
	activeAttributes = loadAttributes()
	loadBolts()
	loadChainTimes()
	loadCreatures()
	loadUndead()
	for i, item := range data.Items {
		data.Items[i].ReloadMS = bolts.ReloadMS[item.ID]
	}
	loadArmourActions()
	loadDirectEffects()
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
	params := []any{data.Levels[id], data.Crit[id], data.Casts[id], data.Attacks[id], data.Variants[id], data.Supports[id], data.Tags[id], data.Ongoing[id]}
	switch id {
	case "Metadata/Items/Gem/SkillGemBlink":
		params = append(params, lightning.Blink)
	case "Metadata/Items/Gem/SkillGemAscendancyElementalStorm":
		params = append(params, lightning.Storm)
	case "Metadata/Items/Gem/SupportGemLivingLightning", "Metadata/Items/Gem/SupportGemLivingLightningTwo":
		params = append(params, lightning.Living)
	case "Metadata/Items/Gem/SupportGemStaticShocks":
		params = append(params, lightning.Static)
	case "Metadata/Items/Gem/SkillGemManaRemnants":
		params = append(params, lightning.Mana)
	}
	if v, ok := data.ChargeSkills[id]; ok {
		params = append(params, v)
	}
	if v, ok := data.Minions[id]; ok {
		params = append(params, v)
	}
	if v, ok := data.Triggers[id]; ok {
		params = append(params, v)
	}
	if v, ok := data.Offence[id]; ok {
		return append(params, v)
	}
	return params
}

// CombatRatings использует пары [уклонение, меткость] из DefaultMonsterStats.
// Первый элемент соответствует первому уровню противника.
type CombatRatings struct {
	MonsterPhysicalCap, MonsterCritBonus          float64
	Monsters                                      [100][2]float64
	EvadeCap, PhysicalCap, DeflectedPct, BlindPct float64
	NearMetres, FarMetres, PenaltyPct             float64
}

func Combat() CombatRatings { return data.CombatRatings }
