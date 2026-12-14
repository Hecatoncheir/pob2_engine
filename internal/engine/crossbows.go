package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func setupBolt(r *calculation.Result, main equipment, g build.Gem, source string, index int) bool {
	a, ok := clientmeta.Ammo(g.ID)
	reload := clientmeta.ReloadSeconds(main.definition.ID)
	if !ok || reload <= 0 {
		warn(r, source, "Для этой базы самострела нет времени зарядки болтов. Проверьте оружие активного набора.")
		return false
	}
	s := r.Stats
	s["BoltReloadBase"] = reload
	s["BoltReloadModifier"] = a.Load.Stats["active_skill_reload_speed_+%_final"]
	s["BoltCount"] = a.Load.Stats["base_number_of_crossbow_bolts"] + math.Floor(a.QualityBolts*float64(g.Quality)/1000)
	s["BoltAttackModifier"] = clientmeta.Level(g.ID, g.Level).Speed
	part := a.Shot.Parts[index]
	if part.Has("never_ignite") {
		r.Modifiers.Add("CannotIgnite", modifier.Base, 1, source)
	}
	if q := a.Shot.Quality["active_skill_ignite_effect_+%_final"]; q > 0 && g.Quality > 0 {
		r.Modifiers.Add("IgniteMagnitude", modifier.More, q*float64(g.Quality)/1000, source+".quality")
	}
	message := "За выстрел учтено одно попадание выбранной части. Магазин в начале боя пуст, смена боеприпаса требует перезарядки."
	if a.Shot.Has("Detonator") {
		message += " Детонация гранат и дополнительные взрывы по подожжённой цели не моделируются."
	} else {
		message += " Для взрыва кристалла предполагается разрушение одного кристалла у цели."
	}
	assumption(r, source+".bolt", message)
	return true
}

// Множитель скорости самой атаки действует только на выстрел.
// У зарядки свой множитель. Общие прибавки скорости действуют на обе фазы.
func boltRate(r *calculation.Result, firing float64) float64 {
	s := r.Stats
	if s["BoltCount"] == 0 {
		return firing
	}
	base := s["WeaponSpeed"] * (1 + s["BoltAttackModifier"]/100)
	if base <= 0 || firing <= 0 || s["BoltReloadModifier"] <= -100 {
		warn(r, "rotation.reload", "Невозможно определить время зарядки самострела.")
		return 0
	}
	s["BoltFiringRate"] = firing
	s["BoltReloadSpeed"] = firing / base
	s["BoltReloadSeconds"] = rules.Number("bolt_reload", s["BoltReloadBase"], s["BoltReloadSpeed"], s["BoltReloadModifier"])
	return rules.Number("bolt_rate", s["BoltCount"], firing, s["BoltReloadSeconds"])
}

// Магазин принадлежит активному самострелу. Смена боеприпаса заменяет остаток.
// В начале боя магазин пуст. Ману за выстрел списываем после перезарядки.
type magazine struct {
	group int
	left  int
}

func (f *fight) loadBolt(g *damageGroup) bool {
	s := g.damage.Stats
	if s["BoltCount"] == 0 || f.magazine.group == g.index && f.magazine.left > 0 {
		return true
	}
	end := f.now + s["BoltReloadSeconds"]
	f.until(min(end, f.seconds))
	if end > f.seconds+1e-9 {
		return false
	}
	f.magazine = magazine{group: g.index, left: int(s["BoltCount"])}
	s["BoltReloads"]++
	return f.now+1e-9 < f.seconds
}

// В длительном цикле один тип болтов расходует полный магазин.
// При чередовании каждый тип приходится заряжать заново.
func cycleWithReloads(groups []*damageGroup, period float64) float64 {
	count := 0
	var cast, reload, average float64
	for _, g := range groups {
		cast += g.attackTime()
		s := g.damage.Stats
		if s["BoltCount"] > 0 {
			count++
			reload += s["BoltReloadSeconds"]
			average = 1/s["Speed"] - g.attackTime()
		}
	}
	if count == 0 {
		return period
	}
	if count == 1 {
		reload = average
	}
	return max(period, cast+reload)
}

func reportBolts(out, s map[string]float64, prefix string) {
	if s["BoltCount"] == 0 {
		return
	}
	for _, key := range []string{"BoltCount", "BoltReloadSeconds", "BoltReloads", "BoltFiringRate"} {
		out[prefix+key] = s[key]
	}
}

func boltTip(add func(string), id string) {
	if a, ok := clientmeta.Ammo(id); ok {
		add(fmt.Sprintf("Болтов при зарядке без качества — %g", a.Load.Stats["base_number_of_crossbow_bolts"]))
		if mod := a.Load.Stats["active_skill_reload_speed_+%_final"]; mod != 0 {
			add(fmt.Sprintf("Множитель скорости перезарядки — %g%%", 100+mod))
		}
	}
}
