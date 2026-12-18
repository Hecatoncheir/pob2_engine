package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Источник выбирается по усиленной группе. Одинаковые сгустки разных
// групп не должны перенаправлять друг другу восстановление.
func remnantFlags(r *calculation.Result, p clientmeta.Part, action, source string) bool {
	key := map[string]string{
		"LifeRemnantsPlayer": "Life", "ScrapCollectorPlayer": "Scrap",
		"MetaRemnantsOfKalguurPlayer": "Ward", "AscendancyMetaRemnantsOfKalguurPlayer": "Ward",
		revelryAction: "Furious",
	}[action]
	if key == "" {
		return false
	}
	switch {
	case p.Has("remnants_affect_allies_in_presence_instead"):
		r.Stats[key+"ToAllies"] = 1
	case p.Has("support_lineage_remnants_grant_cdr_buff_on_collection"):
		r.Stats[key+"Khatal"] = 1
	default:
		return false
	}
	assumption(r, source, "Поддержка срабатывает при подборе сгустка своей группы. Для союзников показан возможный эффект до ограничения их запасов.")
	return true
}

func (f *fight) takeRemnant(key string, value float64) bool {
	s := f.gems.stats
	if s[key+"ToAllies"] > 0 {
		n := s["RemnantAllies"]
		f.gems.add(key+"AlliedPickups", n)
		f.gems.add(key+"AllyPotential", n*value)
		if s[key+"Khatal"] > 0 {
			f.gems.add("AllyKhatalPickups", n)
		}
		return false
	}
	if s[key+"Khatal"] > 0 {
		f.gems.khatal.grant(f.now, 1, s)
	}
	return true
}

func (p *rotationPlan) prepareRemnantBuffs(m build.Model, r *calculation.Result) {
	s, f := r.Stats, p.fight
	if s["ScrapToAllies"]+s["ScrapKhatal"] > 0 {
		f.scrap.pickup = f.takeRemnant
	}
	enabled := s["LifeKhatal"]+s["WardKhatal"]+s["FuriousKhatal"]+s["ScrapKhatal"] > 0
	for _, g := range p.manual {
		if g.bonus("RemnantToAllies")+g.bonus("RemnantKhatal") == 0 {
			continue
		}
		s["ExternalToAllies"], s["ExternalKhatal"] = g.bonus("RemnantToAllies"), g.bonus("RemnantKhatal")
		enabled = enabled || s["ExternalKhatal"] > 0
		f.configureExternal(m, r, g)
		break
	}
	if enabled {
		f.independent = true
		f.gems.khatal.register(p.manual)
	}
	f.gems.khatal.collect(f)
}

func (f *fight) configureExternal(m build.Model, r *calculation.Result, g *damageGroup) {
	s := r.Stats
	n := configured(m, "remnantsCreated", 0)
	if n <= 0 {
		missing(r, "rotation.remnant", "Укажите число созданных остатков усиленного умения для проверки подбора.")
		return
	}
	assumption(r, "rotation.remnant", "Заданные остатки считаются одной партией у героя. Задержка подбора учитывает возраст этой партии.")
	if m.Config["skipRemnants"].Value == "true" || configured(m, "remnantDistancePct", 0) > 100+g.damage.Mods.Resolve("RemnantPickupRange", nil).Increased {
		return
	}
	s["ExternalRemnantCount"] = n + float64(int(n*min(100, g.bonus("RemnantExtraChance"))/100))
	f.gems.khatal.collectAt = max(0, g.bonus("RemnantDelayMS")/1000-configured(m, "remnantAge", 0)) + configured(m, "remnantPickupSeconds", 0)
	f.gems.khatal.pending = true
}

func (k *khatalClock) collect(f *fight) {
	if !k.pending || k.collectAt > f.now+timeEpsilon {
		return
	}
	k.pending = false
	s := f.gems.stats
	n := s["ExternalRemnantCount"]
	if s["ExternalToAllies"] > 0 {
		s["ExternalAlliedPickups"] = n * s["RemnantAllies"]
		if s["ExternalKhatal"] > 0 {
			s["AllyKhatalPickups"] += s["ExternalAlliedPickups"]
		}
		return
	}
	if s["ExternalKhatal"] > 0 {
		k.grant(f.now, int(n), s)
	}
}

func remnantAux(s map[string]float64, mods modifier.List) {
	s["ManaToAllies"] = mods.Resolve("RemnantToAllies", nil).Base
	s["ManaKhatal"] = mods.Resolve("RemnantKhatal", nil).Base
}
