package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type boltStock struct {
	free, onKill, onStun, reloads int
	empowered                     int
	until, bonus                  float64
}

type ammoEvents struct {
	stocks         []*damageGroup
	kills, awarded float64
	credit         remainder
}

// Ручную зарядку нельзя подменять обычной паузой перезарядки.
// При пустом магазине сначала совершаем кувырок. Его длительность
// зависит от персонажа и задаётся вместе с остальными условиями боя.
func rollReload(a supportAction, _ float64) {
	s := a.r.Stats
	s["NoManualReload"] = 1
	s["ReloadRollSeconds"] = a.input("reloadRollSeconds")
	if s["ReloadRollSeconds"] <= 0 {
		missing(a.r, "reloadRollSeconds", "Обычная зарядка запрещена. Укажите длительность кувырка для зарядки болтов.")
	}
	assumption(a.r, a.source+".roll", "Герой совершает кувырок при пустом магазине. В действии клиента нет числовой прибавки к скорости атаки из описания этой поддержки.")
}

func rollRate(r *calculation.Result, firing float64) float64 {
	s := r.Stats
	count := min(s["BoltCount"], s["BoltsOnRoll"])
	s["ShotsPerLoad"] = rules.Number("shots_per_load", count, s["AmmoSaveChance"])
	s["BoltReloadSeconds"] = s["ReloadRollSeconds"]
	if count <= 0 || s["ReloadRollSeconds"] <= 0 {
		return firing
	}
	return rules.Number("bolt_rate", s["ShotsPerLoad"], firing, s["ReloadRollSeconds"])
}

func (p *rotationPlan) trackMagazines() bool {
	f := p.fight
	onKill := false
	for _, g := range p.manual {
		s := g.damage.Stats
		if s["BoltCount"] > 0 && s["HailInterval"] == 0 {
			f.ammo.stocks = append(f.ammo.stocks, g)
		}
		if s["BoltOnKillChance"] > 0 {
			onKill = true
		}
		if s["NoManualReload"] > 0 || g.bonus("ReloadOnStun") > 0 {
			f.independent = true
		}
	}
	return onKill
}

func (p *rotationPlan) prepareAmmo(m build.Model, r *calculation.Result) {
	f := p.fight
	if !p.trackMagazines() {
		return
	}
	f.ammo.kills = configured(m, "crossbowKills", 0)
	if m.Config["crossbowKills"].Value == "" && len(p.groups) == 1 {
		f.ammo.kills = configured(m, "baseKills", 0)
	}
	if m.Config["crossbowKills"].Value == "" && len(p.groups) > 1 && configured(m, "baseKills", 0) > 0 {
		missing(r, "crossbowKills", "Укажите число убийств усиленными умениями самострела из общего числа убийств.")
	}
	if len(f.ammo.stocks) == 0 {
		assumption(r, "support.bolts", "Среди включённых групп нет магазина, который можно пополнить за убийство.")
		return
	}
	assumption(r, "support.bolts", "Заданные убийства распределены по времени боя и учитываются при ближайшем попадании усиленным умением. Доли шанса накапливаются до целого болта.")
	if f.ammo.kills > 0 {
		f.independent = true
	}
}

func (f *fight) reloadOnStun(g *damageGroup) {
	if f.magazine.group != g.index || g.bonus("ReloadOnStun") <= 0 {
		return
	}
	s := g.damage.Stats
	size := int(s["BoltCount"])
	if size <= f.magazine.left {
		return
	}
	g.stock.onStun += size - f.magazine.left
	g.stock.reloads++
	f.magazine.left = size
}

// Поддержка пополняет все типы боеприпасов. До смены типа отдельно
// храним полученные болты, не создавая полных запасных магазинов.
func (f *fight) loadOnKills(g *damageGroup) {
	a := &f.ammo
	chance := g.damage.Stats["BoltOnKillChance"]
	if chance <= 0 || a.kills == 0 || g.damage.ExpectedHits() <= 0 {
		return
	}
	due := math.Floor(f.now*a.kills/f.seconds + timeEpsilon)
	n := int(a.credit.take((due - a.awarded) * min(100, chance) / 100))
	a.awarded = due
	if n == 0 {
		return
	}
	for _, target := range a.stocks {
		s := target.damage.Stats
		stock := &target.stock.free
		if target.index == f.magazine.group {
			stock = &f.magazine.left
		}
		added := min(n, int(s["BoltCount"])-*stock)
		*stock += added
		target.stock.onKill += added
	}
}

func (f *fight) fillMagazine(g *damageGroup) bool {
	s := g.damage.Stats
	count := int(s["BoltCount"])
	if s["NoManualReload"] > 0 {
		count = min(count, int(s["BoltsOnRoll"]))
		if count <= 0 || s["ReloadRollSeconds"] <= 0 {
			g.ready = f.seconds
			return false
		}
	}
	end := f.now + s["BoltReloadSeconds"]
	f.until(min(end, f.seconds))
	if f.dead || end > f.seconds+timeEpsilon {
		return false
	}
	if s["NoManualReload"] > 0 {
		s["ReloadRolls"]++
	} else {
		s["BoltReloads"]++
		f.gemini.reload(f.now)
	}
	f.magazine = magazine{group: g.index, left: count}
	return f.now+timeEpsilon < f.seconds
}
