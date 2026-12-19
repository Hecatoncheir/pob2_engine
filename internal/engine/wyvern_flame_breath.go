package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	flameBreathGem    = "Metadata/Items/Gem/SkillGemWyvernFlameBreath"
	flameBreathAction = "WyvernFlameBreathPlayer"
)

func flameBreathStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	channelStats(m, r, g, a)
	s := r.Stats
	s["AverageHitOnly"] = 1
	rage, free := channelRage(g, a)
	s["ChannelBaseRagePerSecond"], s["FlameBreathRageFreeSeconds"] = rage, free
	if configured(m, "powerCharges", 0) >= 1 {
		rage *= 1 + p.Value(g.Level, "wyvern_devour_empowered_flame_breath_rage_consumption_+%")/100
		lightning := p.Value(g.Level, "wyvern_devour_empowered_flame_breath_base_all_damage_%_to_gain_as_lightning")
		r.Modifiers.Add("GainLightning", modifier.Base, lightning, source)
	}
	s["FlameBreathRagePerSecond"] = rage
	if held := s["ChannelHeldSeconds"]; held > 0 {
		s["FlameBreathBaseRageForHold"] = max(0, max(held, s["ChannelMinSeconds"])-free) * rage
	}
	r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
	r.Modifiers.Add("IgniteChance", modifier.More, p.Value(g.Level, "active_skill_ignite_chance_+%_final"), source)
	r.Modifiers.Add("IgniteMagnitude", modifier.More, p.Value(g.Level, "active_skill_ignite_effect_+%_final"), source)
	warn(r, source, "Оценён один контакт пламени с усилением при доступном заряде энергии. Период контактов, остановка при нехватке свирепости, накопительные поджоги и очередь применения пока не рассчитаны.")
}
