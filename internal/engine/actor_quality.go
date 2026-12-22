package engine

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Качество меняет действие ярости, но не её предел или скорость получения.
func summonQuality(r *calculation.Result, g build.Gem, source string) bool {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 {
		return false
	}
	a := chains[0].Root
	switch a.ID {
	case "SummonSkeletalReaversPlayer":
		r.Modifiers.Add("MinionRageEffect", modifier.Base, a.QualityBonus(g.Quality, "minion_rage_effect_+%"), source+".quality")
	case "SummonSkeletalWarriorsPlayer":
		pct := a.QualityBonus(g.Quality, packLife)
		r.Stats["WarriorLifeMorePct"] = pct
		r.Modifiers.Add("MinionLife", modifier.More, pct, source+".quality")
	default:
		return false
	}
	return true
}

// Прибавка к энергии одного блока не усиливает источники энергии в секунду.
func (b *triggerBank) blockQuality(gem build.Gem, r *calculation.Result) bool {
	if b.profile.Block <= 0 {
		return false
	}
	chains := clientmeta.Actions(gem.ID)
	if len(chains) != 1 {
		return false
	}
	const key = "cast_on_block_gain_X_centienergy_on_block"
	gain := chains[0].Root.QualityBonus(gem.Quality, key)
	if chains[0].Root.Quality[key] == 0 {
		return false
	}
	b.profile.Block += gain / 100
	r.Stats[fmt.Sprintf("Group%dBaseEnergyPerBlock", b.index)] = b.profile.Block
	return true
}
