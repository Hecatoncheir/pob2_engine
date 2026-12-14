package native

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func percent(n float64) float64 { return max(0, min(100, n)) }

func (e Encounter) block(s map[string]float64, mods modifier.List) {
	shield := mods.Resolve("ShieldBlock", nil)
	base := shield.Base
	if replacement := mods.Resolve("ShieldBlockOverride", nil); shield.Known && replacement.Known {
		base = replacement.Base
	}
	cap := clientmeta.Defence().BlockLimit + mods.Resolve("BlockLimit", nil).Base
	if limit := mods.Resolve("BlockLimitOverride", nil); limit.Known {
		cap = limit.Base
	}
	raw := max(0, mods.Resolve("BlockChance", nil).Apply(base, modifier.Floor))
	s["ShieldBlock"] = base
	s["BlockChanceMax"] = percent(cap)
	s["BlockChanceUncapped"] = raw
	s["BlockChanceOverCap"] = rules.Number("excess", raw, s["BlockChanceMax"])
	s["BlockChance"] = rules.Number("capped", raw, s["BlockChanceMax"])
	if e.Conditions["stunned"] || e.Conditions["heavyStunned"] || e.Conditions["frozen"] {
		s["BlockChance"] = 0
	}
	s["BlockChanceForHit"] = s["BlockChance"]
	if e.Conditions["unblockable"] {
		s["BlockChanceForHit"] = 0
	}
	s["BlockedDamagePct"] = percent(mods.Resolve("BlockedDamage", nil).Base)
	for _, key := range []string{"LifeOnBlock", "ManaOnBlock", "EnergyShieldOnBlock"} {
		if a := mods.Resolve(key, nil); a.Known {
			s[key] = a.Base
		}
	}
}
