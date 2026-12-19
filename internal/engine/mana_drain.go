package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const manaDrainAction = "ManaDrainPlayer"
const manaDrainBase = "mana_drain_base_mana_leech_amount"

// Прямое похищение задаётся в единицах маны, без попадания. Качество
// увеличивает количество, а уменьшение скорости растягивает время возврата.
func (f *fight) manaDrain(g *damageGroup) {
	s := f.gems.stats
	v := g.mana
	rate := g.damage.Mods.Resolve("ManaLeechSpeed", nil)
	rate.Increased += g.rite.value("base_mana_leech_rate_+%")
	v.Speed = rate.Apply(1, modifier.Exact)
	amount := g.damage.Stats["ManaDrainBase"] * v.Amount * (1 - f.resistance/100)
	s["ManaDrainAmount"] = amount
	// KeywordPopups.Hinder, если в действии не указаны свои значения.
	s["ManaDrainHinderPct"] = 30
	s["ManaDrainHinderSeconds"] = 4
	if v.Speed <= 0 {
		return
	}
	s["ManaDrainSeconds"] = clientmeta.Recovery().LeechSeconds / v.Speed
	f.mana.addLeech(f.now, amount, v)
}
