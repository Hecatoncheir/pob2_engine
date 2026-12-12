package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func conditions() []row {
	return []row{
		{"id": "castSeconds", "name": "Базовое время применения чар, с", "type": "float"},
		{"id": "increasedDamage", "name": "Дополнительное увеличение урона, %", "type": "float"},
		{"id": "increasedSpeed", "name": "Дополнительное увеличение скорости, %", "type": "float"},
		{"id": "critChance", "name": "Итоговый шанс критического удара, %", "type": "float"},
		{"id": "critBonus", "name": "Дополнительный критический урон, %", "type": "float"},
		{"id": "projectileSpell", "name": "Учитывать урон снарядов", "type": "check"},
		{"id": "customMods", "name": "Свойства из текста предмета", "type": "text"},
	}
}

func customValues(m build.Model, r *calculation.Result) {
	e := equipment{values: map[string]float64{}}
	for _, line := range strings.Split(m.Config["customMods"].Value, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !e.parseValue(strings.ToLower(line)) {
			warn(r, "customMods", "Не учтено свойство «"+line+"»")
		}
	}
	for k, v := range e.values {
		r.Stats[k] += v
	}
}

func (c *Calculator) addSpell(m build.Model, r *calculation.Result, tree map[string]float64, group build.Group, damage []any) {
	element := damage[0].(string)
	lo, hi := damage[1].(float64), damage[2].(float64)
	r.Stats["base."+element+".min"] = lo
	r.Stats["base."+element+".max"] = hi
	if m.Config["castSeconds"].Value == "" {
		return
	}
	param := func(k string) float64 { v, _ := strconv.ParseFloat(m.Config[k].Value, 64); return v }
	h := native.Hit{Kind: "spell", Element: element, Min: lo, Max: hi, Seconds: param("castSeconds"), IncreasedDamage: param("increasedDamage"), IncreasedSpeed: param("increasedSpeed"), CritChance: param("critChance"), CritBonus: param("critBonus")}
	if m.Config["projectileSpell"].Value == "true" {
		h.Kind = "projectileSpell"
	}
	for _, v := range group.Gems[1:] {
		if v.Enabled && c.speed[v.ID] != 0 {
			h.IncreasedSpeed += c.speed[v.ID]
			break
		}
	}
	result, err := h.Estimate(tree)
	if err != nil {
		warn(r, "castSeconds", err.Error())
		return
	}
	r.Stats["AverageDamage"] = result.Average
	r.Stats["Speed"] = result.Rate
	r.Stats["HitDPS"] = result.DPS
	warn(r, "HitDPS", fmt.Sprintf("Оценка для одного попадания без сопротивлений цели. Базовое время %.3g с. Из поддержек учитывается только Rapid Casting I.", h.Seconds))
}
