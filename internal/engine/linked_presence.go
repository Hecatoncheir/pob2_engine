package engine

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const heartID = "Metadata/Items/Gem/SkillGemHeartOfIce"

var iceGrant = regexp.MustCompile("^Grants Skill: Level ([0-9]+) Heart of Ice$")

var iceGrantRU = regexp.MustCompile("^Дарует умение: Ледяное сердце ([0-9]+)-го уровня$")

func heartThreshold(level int) (float64, bool) {
	chains := clientmeta.Actions(heartID)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 1 {
		return 0, false
	}
	value, ok := chains[0].Root.Parts[0].Values[level]["enemies_in_presence_freeze_threshold_+%_final"]
	return value, ok
}

func grantHeart(mods *modifier.List, line, source string) bool {
	match := iceGrant.FindStringSubmatch(line)
	if match == nil {
		match = iceGrantRU.FindStringSubmatch(line)
	}
	if match == nil {
		return false
	}
	level, err := strconv.Atoi(match[1])
	if _, ok := heartThreshold(level); err != nil || !ok {
		return false
	}
	mods.Add("HeartOfIceLevel", modifier.Base, float64(level), source)
	return true
}

func heartEnabled(m build.Model) bool {
	found := false
	for _, g := range m.Groups {
		if len(g.Gems) == 0 || g.Gems[0].ID != heartID {
			continue
		}
		found = true
		if g.Enabled && g.Gems[0].Enabled {
			return true
		}
	}
	// При импорте только предмета отдельной группы дарованного умения может ещё не быть.
	return !found
}

func applyHeart(m build.Model, r *calculation.Result, near bool) bool {
	level := 0
	for _, mod := range r.Modifiers {
		if mod.Stat == "HeartOfIceLevel" {
			level = max(level, int(mod.Value))
		}
	}
	if level == 0 || !heartEnabled(m) {
		return false
	}
	s := r.Stats
	s["HeartOfIceLevel"] = float64(level)
	if !near || s["SpiritReservationDeficit"] > 0 || m.Config["enemyChilled"].Value == "false" {
		return false
	}
	value, ok := heartThreshold(level)
	if !ok {
		return false
	}
	s["HeartOfIceActive"] = 1
	s["PresenceFreezeThresholdPct"] = value
	diagnostic(r, "calculated", "gear.heart", fmt.Sprintf("Ледяное сердце %d-го уровня охлаждает цель в присутствии героя. Изменение порога заморозки %g%%.", level, value))
	return true
}

func linkedPresence(m build.Model, r *calculation.Result, e *native.Encounter) {
	s := r.Stats
	if s["LinkedLevel"] == 0 {
		near := configured(m, "presenceDistance", e.Distance) <= clientmeta.Hazards().Presence
		if applyHeart(m, r, near) {
			s["ChilledTarget"] = 1
			if v := s["MoreAgainstChilled"]; v > 0 && m.Config["enemyChilled"].Value == "" {
				r.Modifiers.Add("Damage.hit", modifier.More, v, "gear.heart.quality")
			}
		}
		if e.Conditions["enemyBlinded"] {
			applySight(r, near)
		}
		return
	}
	rules := clientmeta.Hazards()
	near := configured(m, "presenceDistance", 0) <= rules.Presence
	s["PresenceRadius"] = rules.Presence
	if near && m.Config["presenceDistance"].Value == "" {
		assumption(r, "target.presence", "Противник считается в присутствии героя. Расстояние от героя можно указать отдельно от расстояния до ловушки.")
	}
	if applyHeart(m, r, near) || m.Config["enemyChilled"].Value == "true" {
		s["ChilledTarget"] = 1
	}
	if s["ChilledTarget"] > 0 && !r.Modifiers.Resolve("CannotBlind", nil).Known && r.Modifiers.Resolve("BlindChilled", nil).Known && m.Config["enemyBlinded"].Value == "" {
		blindAfterHit(m, r, e)
	}
	if e.Conditions["enemyBlinded"] {
		applySight(r, near)
	}
}

func blindAfterHit(m build.Model, r *calculation.Result, e *native.Encounter) {
	before := maps.Clone(r.Stats)
	e.Apply(m.Level, before, r.Modifiers)
	chance := e.AttackChance(before, r.Modifiers)
	if chance <= 0 {
		return
	}
	r.Stats["OpeningHitChance"] = chance
	r.Stats["OpeningCritChance"], _ = native.CriticalStats(r.Modifiers, modifier.Scope{"attack": true, "hit": true})
	e.Conditions["enemyBlinded"] = true
	assumption(r, "target.blind", "Первый удар рассчитан до ослепления. После него для охлаждённой цели принято постоянное ослепление. Защита показана для этого состояния.")
}

func applySight(r *calculation.Result, near bool) {
	s := r.Stats
	s["EnemyBlindCritPct"] = r.Modifiers.Resolve("EnemyBlindCrit", nil).Increased
	if !near || !r.Modifiers.Resolve("StolenSight", nil).Known {
		return
	}
	sight := clientmeta.Hazards().Sight
	scale := r.Modifiers.Resolve("BlindEffect", nil).Apply(1, modifier.Exact)
	s["StolenSight"] = 1
	r.Modifiers.Add("Accuracy", modifier.More, sight[0]*scale, "condition.stolenSight")
	r.Modifiers.Add("Evasion", modifier.More, sight[1]*scale, "condition.stolenSight")
	r.Modifiers.Add("CritChance", modifier.Increase, sight[2]*scale, "condition.stolenSight")
	s["Accuracy"] = r.Modifiers.Resolve("Accuracy", nil).Apply(0, modifier.Floor)
	s["Evasion"] *= 1 + sight[1]*scale/100
	diagnostic(r, "calculated", "tree.sight", "Похищенное зрение усиливает меткость, уклонение и шанс критического удара с учётом эффекта ослепления.")
}

func reportIncoming(m build.Model, r *calculation.Result) {
	s := r.Stats
	if r.Modifiers.Resolve("CannotTakeCritical", nil).Known {
		s["EnemyCritChance"] = 0
	} else if m.Config["enemyBaseCrit"].Value != "" {
		s["EnemyCritChance"] = min(100, max(0, configured(m, "enemyBaseCrit", 0)*(1+s["EnemyBlindCritPct"]/100)))
	}
	if r.Modifiers.Resolve("UnluckyEnemyCrit", nil).Known {
		if chance, known := s["EnemyCritChance"]; known {
			s["EnemyCritChance"] = chance * chance / 100
		}
	}
	if a := r.Modifiers.Resolve("LifeRecovery", nil); a.Known {
		s["LifeRecoveryPct"] = a.Increased
	}
	if a := r.Modifiers.Resolve("SelfWitherEffect", nil); a.Known || m.Config["selfWitheredStacks"].Value != "" || m.Config["incomingDot"].Value != "" {
		stacks := configured(m, "selfWitheredStacks", 0)
		s["SelfWitheredPct"] = math.Max(0, a.Apply(stacks*clientmeta.Ailments().WitherPct, modifier.Exact))
		s["IncomingDotAfterWither"] = configured(m, "incomingDot", 0) * (1 + s["SelfWitheredPct"]/100)
	}
}
