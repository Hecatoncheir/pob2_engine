package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const bearRampageAction = "BearRampagePlayer"

func bearRampageStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	channelStats(m, r, g, a)
	s := r.Stats
	s["AverageHitOnly"] = 1
	rage, free := channelRage(g, a)
	s["ChannelBaseRagePerSecond"], s["RampageRageFreeSeconds"] = rage, free
	if held := s["ChannelHeldSeconds"]; held > 0 {
		s["RampageBaseRageForHold"] = max(0, held-free) * rage
	}
	s["RampageInitialStanceAddedSeconds"] = p.Value(g.Level, "bear_skills_additional_base_attack_time_when_performing_from_default_stance") / 1000
	s["RampageShapeshiftMinAddedSeconds"] = p.Value(g.Level, "shapeshift_minimum_channel_time_ms_+") / 1000
	r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
	warn(r, source, "Показан один удар. Базовый расход свирепости оценён за заданное время, без остановки при её нехватке. Рывок, период ударов и сотрясения ещё не рассчитаны.")
}
