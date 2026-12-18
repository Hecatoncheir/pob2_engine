package engine

import (
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	avatarAction  = "UnboundAvatarPlayer"
	trinityAction = "TrinityPlayer"
)

type elementalState struct {
	amounts, last      [3]float64
	hits, chills       remainder
	fury, until, ready float64
}

func elementalAura(m build.Model, r *calculation.Result, a clientmeta.Action, g build.Gem, value func(string) float64, duration float64, source string) {
	s := r.Stats
	if a.ID == avatarAction {
		s["UnboundInitial"] = configured(m, "initialUnboundFury", 0)
		s["UnboundRequired"] = value("ailment_bearer_required_stacks_to_use")
		s["UnboundDuration"] = duration
		s["UnboundCooldown"] = float64(a.Cooldown[g.Level][1]) / 1000
		s["UnboundMorePct"] = value("ailment_bearer_elemental_damage_+%_final")
		assumption(r, source, "Воплощение включается при полном запасе ярости и готовности умения. Вклад попаданий в состояния считается по среднему урону.")
		return
	}
	s["AffinityGain"] = value("trinity_resonance_to_grant")
	s["AffinityLoss"] = value("trinity_loss_per_hit")
	s["AffinityDelay"] = value("trinity_resonance_decay_delay_ms") / 1000
	s["AffinityDecay"] = value("trinity_resonance_loss_per_second")
	// В stat_descriptions.csd шаг равен 30, хотя в имени поля осталось 50.
	s["AffinityMorePer30Pct"] = value("trinity_damage_+%_final_to_grant_per_50_resonance")
	s["AffinitySpeedPct"] = value("trinity_skill_speed_+%_while_all_resonance_is_at_least_250_to_grant")
	assumption(r, source, "Преобладающая стихия определяется по среднему урону попадания. При равенстве учитывается первая в порядке холод, огонь, молния.")
}

func (f *fight) openElements() {
	s := f.gems.stats
	if s["UnboundRequired"] <= 0 {
		return
	}
	f.gems.elements.fury = s["UnboundInitial"]
	f.gems.track = true
	f.activateAvatar()
}

func (f *fight) activateAvatar() {
	t := &f.gems
	v := &t.elements
	if f.now < v.ready || v.fury < t.stats["UnboundRequired"] {
		return
	}
	v.fury = 0
	v.until = f.now + t.stats["UnboundDuration"]
	v.ready = f.now + t.stats["UnboundCooldown"]
	t.add("UnboundActivations", 1)
	t.add("UnboundSeconds", min(f.seconds, v.until)-f.now)
	t.stats["UnboundFury"] = 0
}

// KeywordPopups различает обычное состояние и обездвиживание.
func (f *fight) gainFury(g *damageGroup, event string) {
	v, s := &f.gems.elements, f.gems.stats
	if s["UnboundRequired"] <= 0 || g.minion || f.now < v.until {
		return
	}
	n := 0.
	switch event {
	case "Ignite", "Shock", "Chill":
		n = 1
	case "Freeze", "Electrocute":
		n = 6
	default:
		return
	}
	v.fury = min(s["UnboundRequired"], v.fury+n)
	s["UnboundFury"] = v.fury
	f.activateAvatar()
}

func (v *elementalState) sum() float64 { return v.amounts[0] + v.amounts[1] + v.amounts[2] }

func (v *elementalState) speed(s map[string]float64) float64 {
	if v.sum() >= 250 {
		return s["AffinitySpeedPct"]
	}
	return 0
}

func (v *elementalState) decay(s map[string]float64, from, to float64) {
	if s["AffinityGain"] <= 0 {
		return
	}
	for i, n := range v.amounts {
		span := max(0, to-max(from, v.last[i]+s["AffinityDelay"]))
		v.amounts[i] = max(0, n-span*s["AffinityDecay"])
		s[damageElements[i+1]+"Affinity"] = v.amounts[i]
	}
}

func (v *elementalState) attune(s map[string]float64, d native.SkillDamage, now float64) {
	if s["AffinityGain"] <= 0 {
		return
	}
	index := -1
	best := 0.
	for i := range v.amounts {
		if x := d.Stats[damageElements[i+1]+"Average"]; x > best {
			index, best = i, x
		}
	}
	if index < 0 {
		return
	}
	count := v.hits.take(d.ExpectedHits())
	if count <= 0 {
		return
	}
	for i, n := range v.amounts {
		if i == index {
			v.last[i] = now
			v.amounts[i] = min(100, n+count*s["AffinityGain"])
		} else {
			v.amounts[i] = max(0, n-count*s["AffinityLoss"])
		}
		s[damageElements[i+1]+"Affinity"] = v.amounts[i]
	}
	s["AffinityPeak"] = max(s["AffinityPeak"], v.sum())
}

func (v *elementalState) more(s map[string]float64, now float64) float64 {
	bonus := math.Floor(v.sum()/30) * s["AffinityMorePer30Pct"]
	if now < v.until {
		return (1+bonus/100)*(1+s["UnboundMorePct"]/100) - 1
	}
	return bonus / 100
}

func (f *fight) elementalHit(g *damageGroup, d native.SkillDamage) native.SkillDamage {
	s, v := f.gems.stats, &f.gems.elements
	if s["AffinityGain"]+s["UnboundRequired"]+s["PinnaclePerCharge"] <= 0 {
		return d
	}
	if s["UnboundRequired"] > 0 && v.fury >= s["UnboundRequired"] {
		f.activateAvatar()
	}
	unbound := f.now < v.until || f.now < f.gems.instant.pinnacleEnd
	more := f.pinnacleMultiplier()*(1+v.more(s, f.now)) - 1
	if more > 0 || unbound {
		d.Stats = maps.Clone(d.Stats)
		g.addElemental(d, more, unbound)
		s["ElementalPeakMorePct"] = max(s["ElementalPeakMorePct"], 100*more)
	}
	v.attune(s, d, f.now)
	if !unbound && s["UnboundRequired"] > 0 && canChill(d) && v.chills.take(d.ExpectedHits()) >= 1 {
		f.gainFury(g, "Chill")
	}
	return d
}

func canChill(d native.SkillDamage) bool {
	if d.Target.Threshold <= 0 || d.Stats["ElementalFocus"] > 0 || d.Mods.Resolve("CannotChill", nil).Known {
		return false
	}
	// GameConstants.ChillEffectMultiplier и нижняя граница из KeywordPopups.
	pct := 100 * d.Stats["ColdAverage"] / d.Target.Threshold
	return d.Mods.Resolve("ChillMagnitude", nil).Apply(pct, modifier.Exact) >= 30
}

func (g *damageGroup) addElemental(d native.SkillDamage, more float64, unbound bool) {
	p := &g.support.procs
	for i := 1; i <= 3; i++ {
		key := damageElements[i] + "Average"
		extra := d.Stats[key] * more
		d.Stats[key] += extra
		d.Stats["AverageDamage"] += extra
		if g.link == nil {
			p.extra[i] += extra
		}
	}
	if !unbound {
		return
	}
	ignite := max(0, d.Stats["AverageDamage"]-d.IgniteBase())
	shock := max(0, d.Stats["AverageDamage"]-d.ShockBase())
	if d.Mods.Resolve("NoLightningShock", nil).Known {
		shock = max(0, shock-d.Stats["LightningAverage"])
	}
	d.Stats["UnboundFreeze"] = 1
	d.Stats["UnboundIgnite"] = ignite
	d.Stats["UnboundShock"] = shock
	if g.link == nil {
		p.igniteExtra += ignite
		p.shockExtra += shock
	}
}
