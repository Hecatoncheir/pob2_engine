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
	Load          Part
	Shot          Action
	QualityBolts  float64
	QualityReload float64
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
		if len(chains) != 1 {
			continue
		}
		root := chains[0].Root
		switch {
		case root.ID == "MeleeCrossbowPlayer":
			registerBasicBolt(id, chains[0])
		case root.Has("CrossbowAmmoSkill"):
			registerBolt(id, chains[0])
		case root.Has("Grenade") && root.Has("DetonatesAfterTime"):
			registerGrenade(id, root)
		}
	}
}

// Для обычного болта выстрел находится в корне, а связанное
// действие возвращает стандартный магазин после смены боеприпаса.
func registerBasicBolt(id string, c Chain) {
	if c.Unused || len(c.Root.Parts) != 1 || len(c.Linked) != 1 || len(c.Linked[0].Parts) != 1 {
		return
	}
	load := c.Linked[0].Parts[0]
	a := Ammunition{Load: load, Shot: c.Root}
	if !load.Has("crossbow_ammo_skill_binds_default_attack") || !load.Has("base_deal_no_damage") || a.Count(1) <= 0 {
		return
	}
	ammo[id] = a
	data.Attacks[id] = attackParts(c.Root, "Обычный болт")
}

// Выбор боеприпаса сам по себе не наносит урона. Скорость и стоимость
// берём у выстрела, вместимость и время зарядки — у родительского действия.
func registerBolt(id string, chain Chain) {
	if len(chain.Root.Parts) != 1 || len(chain.Linked) != 1 {
		return
	}
	shot := chain.Linked[0]
	if !shot.Has("CrossbowSkill") || !shot.Has("Hit") || len(shot.Parts) == 0 || len(bolts.Levels[shot.ID]) == 0 {
		return
	}
	load := chain.Root.Parts[0]
	a := Ammunition{
		Load: load, Shot: shot,
		QualityBolts:  chain.Root.Quality["base_number_of_crossbow_bolts"],
		QualityReload: chain.Root.Quality["active_skill_reload_speed_+%_final"],
	}
	if !load.Has("base_deal_no_damage") {
		return
	}
	if a.Count(1) <= 0 && !(shot.ID == "CrossbowRequiemPlayer" && load.Has("crossbow_ammo_has_no_ammo")) {
		return
	}
	ammo[id] = a
	data.Levels[id] = bolts.Levels[shot.ID]
	data.Attacks[id] = attackParts(shot, "Болт")
}

// Качество зарядки меняет тот же параметр, что и штраф самого боеприпаса.
func (a Ammunition) ReloadModifier(quality int) float64 {
	return a.Load.Stats["active_skill_reload_speed_+%_final"] + a.QualityReload*float64(quality)/1000
}

func (a Ammunition) Count(level int) float64 {
	const key = "base_number_of_crossbow_bolts"
	if n, ok := a.Load.Values[level][key]; ok {
		return n
	}
	return a.Load.Stats[key]
}

var grenades = map[string]Action{}

func Grenade(id string) (Action, bool) { v, ok := grenades[id]; return v, ok }

func registerGrenade(id string, root Action) {
	if len(root.Parts) == 0 || len(root.Cooldown) == 0 || len(data.Levels[id]) == 0 || root.Parts[0].Stats["base_skill_detonation_time"] <= 0 {
		return
	}
	grenades[id] = root
	data.Attacks[id] = attackParts(root, "Взрыв гранаты")
}

// Для частей с отдельным условием игрок выбирает сценарий явно.
// Облако, конус без собственной шкалы и цепной разряд не являются ещё одним болтом.
var alternateHits = map[string]string{
	"ExplosiveShotExplosionPlayer":           "Взрыв",
	"GlacialBoltWallPlayer":                  "Взрыв кристалла",
	"FragmentationRoundsFreezeShatterPlayer": "Раскол замороженной цели",
	"ShockburstShardsExplosionPlayer":        "Импульс по цели с состоянием молнии",
	"HighVelocityRoundsArmourBrokenPlayer":   "Попадание при полном разрушении брони",
	"IceShardsShardPlayer":                   "Взрыв осколка",
	"PlasmaBlastExplosionPlayer":             "Взрыв плазмы",
	"SiegeCascadeExplodePlayer":              "Взрыв",
	"StormblastBoltsExplosionPlayer":         "Взрыв при детонации",
	"ClusterGrenadeMiniPlayer":               "Взрыв одной малой гранаты",
}

func attackParts(action Action, label string) []Attack {
	parts := []Attack{rangedPart(action, 0, label)}
	if len(action.Parts) > 1 {
		if name := alternateHits[action.Parts[1].ID]; name != "" {
			parts = append(parts, rangedPart(action, 1, name))
		}
	}
	return parts
}

func conversionOf(action Action, index int) (string, float64) {
	for _, element := range []string{"cold", "lightning", "fire"} {
		key := "active_skill_base_physical_damage_%_to_convert_to_" + element
		v := action.Parts[index].Stats[key]
		if index > 0 && action.Has("CrossbowSkill") {
			v += action.Parts[0].Stats[key]
		}
		if v > 0 {
			return element, min(100, v)
		}
	}
	return "physical", 0
}

func rangedPart(shot Action, index int, label string) Attack {
	p := shot.Parts[index]
	element, conversion := conversionOf(shot, index)
	// У взрыва огненного болта нет отдельной шкалы урона. У кристалла она своя.
	scales := p.Damage
	if p.ID == "ExplosiveShotExplosionPlayer" {
		scales = shot.Parts[0].Damage
	}
	damage := make(map[int]int, len(scales))
	for level, v := range scales {
		damage[level] = int(v)
	}
	return Attack{Label: label, Effect: p.ID, Weapon: "crossbow", Element: element, Conversion: conversion, Damage: damage}
}
