package engine

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

//go:embed runes.json
var runeData []byte

type runeEntry struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	RU     string         `json:"ru"`
	Level  int            `json:"level"`
	Slot   int            `json:"slot"`
	Stats  map[string]int `json:"stats"`
	Effect string         `json:"effect"`
}

type runeRule struct {
	stat, label string
	divide      float64
}

var runeRules = map[string]runeRule{
	"base_maximum_life":                                {"LifeBonus", "+%g к максимуму здоровья", 1},
	"base_maximum_mana":                                {"ManaBonus", "+%g к максимуму маны", 1},
	"base_maximum_energy_shield":                       {"EnergyShield", "+%g к максимуму энергетического щита", 1},
	"additional_strength":                              {"Str", "+%g к силе", 1},
	"additional_dexterity":                             {"Dex", "+%g к ловкости", 1},
	"additional_intelligence":                          {"Int", "+%g к интеллекту", 1},
	"base_fire_damage_resistance_%":                    {"FireResist", "+%g%% к сопротивлению огню", 1},
	"base_cold_damage_resistance_%":                    {"ColdResist", "+%g%% к сопротивлению холоду", 1},
	"base_lightning_damage_resistance_%":               {"LightningResist", "+%g%% к сопротивлению молнии", 1},
	"base_chaos_damage_resistance_%":                   {"ChaosResist", "+%g%% к сопротивлению хаосу", 1},
	"base_resist_all_elements_%":                       {"FireResist ColdResist LightningResist", "+%g%% ко всем сопротивлениям стихиям", 1},
	"local_accuracy_rating":                            {"Accuracy", "+%g к меткости", 1},
	"spell_damage_+%":                                  {"Damage.spell", "Урон чар увеличен на %g%%", 1},
	"energy_shield_recharge_rate_+%":                   {"EnergyShieldRechargeRate", "Скорость перезарядки щита увеличена на %g%%", 1},
	"mana_regeneration_rate_+%":                        {"ManaRegenRate", "Скорость восстановления маны увеличена на %g%%", 1},
	"life_regeneration_rate_per_minute_%":              {"LifeRegenPct", "Восстановление %g%% здоровья в секунду", 60},
	"non_skill_base_all_damage_%_to_gain_as_fire":      {"GainFire", "%g%% урона дополнительно огнём", 1},
	"non_skill_base_all_damage_%_to_gain_as_cold":      {"GainCold", "%g%% урона дополнительно холодом", 1},
	"non_skill_base_all_damage_%_to_gain_as_lightning": {"GainLightning", "%g%% урона дополнительно молнией", 1},
	"local_life_leech_from_physical_damage_permyriad":  {"PhysicalLifeLeech", "%g%% физического урона похищается в виде здоровья", 100},
	"local_mana_leech_from_physical_damage_permyriad":  {"PhysicalManaLeech", "%g%% физического урона похищается в виде маны", 100},
	"local_physical_damage_+%":                         {"weapon.Damage.physical", "Физический урон увеличен на %g%%", 1},
	"local_attack_speed_+%":                            {"weapon.Speed.attack", "Скорость атаки увеличена на %g%%", 1},
	"local_armour_and_evasion_and_energy_shield_+%":    {"defence", "Защитные свойства предмета увеличены на %g%%", 1},
}

type runeEffect struct {
	entry                 runeEntry
	mods, weapon, defence modifier.List
}

var runeOptions = loadRunes()

func loadRunes() map[int][]runeEffect {
	var entries []runeEntry
	if err := json.Unmarshal(runeData, &entries); err != nil {
		panic(err)
	}
	out := map[int][]runeEffect{}
	for _, v := range entries {
		effect := runeEffect{entry: v}
		if !effect.resolve() {
			continue
		}
		for _, category := range []int{1, 3, 4} {
			if v.Slot == category || v.Slot == 0 {
				out[category] = append(out[category], effect)
			}
		}
	}
	return out
}

func (effect *runeEffect) resolve() bool {
	if len(effect.entry.Stats) != 1 {
		return effect.damageRange()
	}
	for key, n := range effect.entry.Stats {
		rule, ok := runeRules[key]
		if !ok {
			return false
		}
		amount := float64(n) / rule.divide
		effect.entry.Effect = fmt.Sprintf(rule.label, amount)
		kind := modifier.Base
		if strings.HasSuffix(key, "_+%") {
			kind = modifier.Increase
		}
		for _, stat := range strings.Fields(rule.stat) {
			effect.add(stat, kind, amount)
		}
	}
	return true
}

func (effect *runeEffect) add(stat, kind string, amount float64) {
	switch {
	case stat == "defence":
		for _, name := range []string{"Armour", "Evasion", "EnergyShield"} {
			effect.defence.Add(name, kind, amount, "")
		}
	case strings.HasPrefix(stat, "weapon."):
		effect.weapon.Add(strings.TrimPrefix(stat, "weapon."), kind, amount, "")
	default:
		effect.mods.Add(stat, kind, amount, "")
	}
}

func (effect *runeEffect) damageRange() bool {
	if len(effect.entry.Stats) != 2 {
		return false
	}
	for _, part := range []string{"physical", "cold", "fire", "lightning"} {
		suffix := "_added_" + part + "_damage"
		min, ok := effect.entry.Stats["local_minimum"+suffix]
		max, valid := effect.entry.Stats["local_maximum"+suffix]
		if !ok || !valid || max < min {
			continue
		}
		label := map[string]string{"physical": "физического урона", "cold": "урона холодом", "fire": "урона огнём", "lightning": "урона молнией"}
		effect.entry.Effect = fmt.Sprintf("Добавляет %d–%d %s", min, max, label[part])
		if part == "physical" {
			effect.weapon.Add("Min", modifier.Base, float64(min), "")
			effect.weapon.Add("Max", modifier.Base, float64(max), "")
		} else {
			effect.mods.Add("AddedMin."+part, modifier.Base, float64(min), "")
			effect.mods.Add("AddedMax."+part, modifier.Base, float64(max), "")
		}
		return true
	}
	return false
}

type runeSockets struct {
	count, limit, category int
	selected               []string
	locked, countSet       bool
	invalid                string
	weapon                 modifier.List
}

func (s *runeSockets) readCount(value string) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 0 || s.countSet {
		s.invalid = "Неверное количество гнёзд для рун"
		return
	}
	s.count, s.countSet = n, true
}

func (e *equipment) prepareRunes() {
	s := &e.runes
	id := e.definition.ID
	switch {
	case e.unverified || s.locked:
	case strings.Contains(id, "/Armours/"):
		s.category, s.limit = 4, 1
	case e.categoryIs("/Wands/") || e.categoryIs("/Staves/"):
		s.category, s.limit = 3, 1
	case e.definition.Weapon[2] > 0 && !e.categoryIs("/Traps/"):
		s.category, s.limit = 1, 1
	}
	if s.limit > 0 && (e.categoryIs("/TwoHandWeapons/") || e.categoryIs("/BodyArmours/")) {
		s.limit = 2
	}
	if s.count > s.limit || len(s.selected) > s.count {
		s.invalid = "Проверьте тип предмета и количество открытых гнёзд"
	}
	if s.invalid == "" {
		s.invalid = e.applyRunes()
	}
	if s.invalid != "" {
		e.unknown = append(e.unknown, unsupportedLine{s.invalid, "runes"})
	}
}

func (e *equipment) applyRunes() string {
	s := &e.runes
	options := runeOptions[s.category]
	effects := []runeEffect{}
	for _, id := range s.selected {
		n := slices.IndexFunc(options, func(v runeEffect) bool { return strings.EqualFold(v.entry.ID, id) })
		if n < 0 {
			return "Руна недоступна для этой базы — " + id
		}
		effect := options[n]
		if len(effect.defence) > 0 && e.hasDefenceHeader() {
			return "Для изменения местной защиты уберите итоговые значения из заголовка"
		}
		if len(effect.weapon) > 0 && e.hasWeaponHeader() {
			return "Для изменения местных свойств уберите итоговые значения оружия из заголовка"
		}
		effects = append(effects, effect)
	}
	for i, effect := range effects {
		e.level = max(e.level, effect.entry.Level)
		key := fmt.Sprintf("rune.%d", i+1)
		appendRune(&e.mods, effect.mods, key)
		e.addRuneDefence(effect.defence, key)
		appendRune(&s.weapon, effect.weapon, key)
		s.selected[i] = effect.entry.ID
	}
	return ""
}

// Общий множитель руны усиливает только имеющиеся на предмете виды защиты.
func (e *equipment) addRuneDefence(mods modifier.List, source string) {
	for i, key := range []string{"Armour", "Evasion", "EnergyShield"} {
		value := mods.Resolve(key, nil)
		if value.Known && (e.definition.Defence[i] > 0 || e.local.Resolve(key, nil).Base > 0) {
			e.local.Add(key, modifier.Increase, value.Increased, source)
		}
	}
}

func appendRune(dst *modifier.List, mods modifier.List, source string) {
	for _, m := range mods {
		m.Source = source
		*dst = append(*dst, m)
	}
}
func (e equipment) hasDefenceHeader() bool {
	for _, key := range []string{"Armour", "EnergyShield", "Evasion"} {
		if e.mods.Resolve(key, nil).Known {
			return true
		}
	}
	return false
}
func (e equipment) hasWeaponHeader() bool {
	for _, line := range e.unknown {
		key, _, _ := strings.Cut(strings.ToLower(line.Line), ":")
		switch key {
		case "physical damage", "физический урон", "attacks per second", "атак в секунду":
			return true
		}
	}
	return false
}
func (s runeSockets) choices() row {
	options := []runeEntry{}
	for _, v := range runeOptions[s.category] {
		options = append(options, v.entry)
	}
	return row{"count": s.count, "limit": s.limit, "selected": s.selected, "options": options, "error": s.invalid}
}

func (e equipment) defenceValues() row {
	result := row{}
	for _, key := range []string{"Armour", "Evasion", "EnergyShield", "RunicWard"} {
		if stat := e.mods.Resolve(key, nil); stat.Known {
			result[key] = stat.Apply(0, modifier.Floor)
		}
	}
	return result
}
