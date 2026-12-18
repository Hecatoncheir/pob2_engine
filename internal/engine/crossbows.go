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

func setupBolt(m build.Model, r *calculation.Result, main equipment, g build.Gem, source string, index int) bool {
	a, ok := clientmeta.Ammo(g.ID)
	reload := clientmeta.ReloadSeconds(main.definition.ID)
	if !ok || reload <= 0 {
		warn(r, source, "Для этой базы самострела нет времени зарядки болтов. Проверьте оружие активного набора.")
		return false
	}
	s := r.Stats
	s["BoltReloadBase"] = reload
	s["BoltReloadModifier"] = a.Load.Stats["active_skill_reload_speed_+%_final"]
	s["BoltCount"] = a.Count(g.Level) + math.Floor(a.QualityBolts*float64(g.Quality)/1000)
	s["BoltAttackModifier"] = clientmeta.Level(g.ID, g.Level).Speed
	part := a.Shot.Parts[index]
	if part.Has("never_ignite") {
		r.Modifiers.Add("CannotIgnite", modifier.Base, 1, source)
	}
	if q := a.Shot.Quality["active_skill_ignite_effect_+%_final"]; q > 0 && g.Quality > 0 {
		r.Modifiers.Add("IgniteMagnitude", modifier.More, q*float64(g.Quality)/1000, source+".quality")
	}
	if a.Shot.ID == "CrossbowRequiemPlayer" || a.Shot.ID == "HailstormRoundsPlayer" {
		passiveBoltStats(m, r, a, g, source)
		s["SpecialBoltLevel"] = float64(g.Level)
		return true
	}
	if s["BoltCount"] < 1 {
		warn(r, source, "Неизвестен размер магазина на этом уровне.")
		return false
	}
	boltProperties(m, r, a, g, part, source)
	assumption(r, source+".bolt", "Магазин в начале боя пуст, смена боеприпаса требует перезарядки. При явном выборе второй части учитывается только она.")
	return true
}

// Множитель скорости самой атаки действует только на выстрел.
// У зарядки свой множитель. Общие прибавки скорости действуют на обе фазы.
func boltRate(r *calculation.Result, firing float64) float64 {
	s := r.Stats
	if s["BoltCount"] == 0 {
		return firing
	}
	s["BoltCount"] += r.Modifiers.Resolve("ExtraBolts", nil).Base
	s["BoltReloadModifier"] = r.Modifiers.Resolve("ReloadSpeed", nil).Apply(100+s["BoltReloadModifier"], modifier.Exact) - 100
	s["AmmoSaveChance"] = min(99, max(0, r.Modifiers.Resolve("SaveAmmo", nil).Base))
	s["ShotsPerLoad"] = rules.Number("shots_per_load", s["BoltCount"], s["AmmoSaveChance"])
	if s["AmmoSaveChance"] > 0 {
		assumption(r, "rotation.ammo", "Экономия боеприпасов распределена равномерно по выстрелам. Короткая серия может отличаться.")
	}
	// Время удержания добавляется только к выстрелу.
	base := (1 + s["BoltAttackModifier"]/100) / (1/s["WeaponSpeed"] + s["PlasmaChargeSeconds"])
	// Скорость выстрела этой поддержки не ускоряет зарядку магазина.
	base *= 1 + r.Modifiers.Resolve("ShotSpeedOnly", nil).Base/100
	if base <= 0 || firing <= 0 || s["BoltReloadModifier"] <= -100 {
		warn(r, "rotation.reload", "Невозможно определить время зарядки самострела.")
		return 0
	}
	s["BoltFiringRate"] = firing
	if s["NoManualReload"] > 0 {
		return rollRate(r, firing)
	}
	s["BoltReloadSpeed"] = firing / base
	s["BoltReloadSeconds"] = rules.Number("bolt_reload", s["BoltReloadBase"], s["BoltReloadSpeed"], s["BoltReloadModifier"])
	if instant := r.Modifiers.Resolve("InstantReloadChance", nil).Base; instant > 0 {
		s["InstantReloadChance"] = min(100, instant)
		s["BoltReloadSeconds"] *= 1 - s["InstantReloadChance"]/100
	}
	if s["HailInterval"] > 0 {
		s["ShotsPerLoad"] = 1
		return min(firing, 1/(min(s["BoltCount"], s["HailMinBolts"])*s["BoltReloadSeconds"]))
	}
	return rules.Number("bolt_rate", s["ShotsPerLoad"], firing, s["BoltReloadSeconds"])
}

// Магазин принадлежит активному самострелу. Смена боеприпаса заменяет остаток.
// В начале боя магазин пуст. Ману за выстрел списываем после перезарядки.
type magazine struct {
	group int
	left  int
}

func (f *fight) loadBolt(g *damageGroup) bool {
	s := g.damage.Stats
	if s["HailInterval"] > 0 || s["BoltCount"] == 0 || f.magazine.group == g.index && f.magazine.left > 0 {
		return true
	}
	if f.emergencyLoad(g) {
		return true
	}
	if g.stock.free > 0 {
		f.magazine = magazine{group: g.index, left: g.stock.free}
		g.stock.free = 0
		return true
	}
	return f.fillMagazine(g)
}

// В длительном цикле один тип болтов расходует полный магазин.
// При чередовании каждый тип приходится заряжать заново.
func cycleWithReloads(groups []*damageGroup, period float64) float64 {
	count := 0
	var cast, reload, average float64
	for _, g := range groups {
		cast += g.attackTime()
		s := g.damage.Stats
		if s["BoltCount"] > 0 && s["HailInterval"] == 0 {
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

func (g *damageGroup) reportBolts(out map[string]float64, prefix string) {
	s := g.damage.Stats
	if s["BoltCount"] == 0 {
		return
	}
	for _, key := range []string{"BoltCount", "ShotsPerLoad", "AmmoSaveChance", "SavedBolts", "BoltReloadSeconds", "BoltReloads", "BoltFiringRate"} {
		out[prefix+key] = s[key]
	}
	if g.stock.onKill > 0 {
		out[prefix+"BoltsFromKills"] = float64(g.stock.onKill)
	}
	if g.stock.reloads > 0 {
		out[prefix+"BoltsFromStuns"] = float64(g.stock.onStun)
		out[prefix+"StunReloads"] = float64(g.stock.reloads)
	}
	for _, key := range []string{"ReloadRolls", "BoltsOnRoll"} {
		if s[key] > 0 {
			out[prefix+key] = s[key]
		}
	}
}

func boltTip(add func(string), id string, level int) {
	if a, ok := clientmeta.Ammo(id); ok {
		add(fmt.Sprintf("Болтов при зарядке без качества — %g", a.Count(level)))
		if mod := a.Load.Stats["active_skill_reload_speed_+%_final"]; mod != 0 {
			add(fmt.Sprintf("Множитель скорости перезарядки — %g%%", 100+mod))
		}
	}
}
