package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Счётчики относятся к окну перед действием, а не ко всей ротации.
// Предел ограничивает результат, а не количество срабатываний.
type combatCounter struct {
	source, input, stats, kind string
	cap                        float64
}

var combatCounters = []combatCounter{
	{"BlindPerDarkness", "darknessSpentEight", "BlindEffect", modifier.Increase, 30},
	{"ChaosPerDarkness", "darknessSpentEight", "Damage.chaos", modifier.Increase, 30},
	{"PenetrationPerGloryUse", "glorySkillsSix", "Penetration.elemental", modifier.Base, 0},
	{"PerPierce", "pierceCount", "Damage", modifier.Increase, 0},
	{"CastPerSpell", "spellsEight", "Speed.spell", modifier.Increase, 0},
	{"StunPerHit", "receivedHits", "StunThreshold", modifier.Increase, 100},
	{"AreaPerIgnite", "ignitionsEight", "SkillArea", modifier.Increase, 40},
	{"CritPerPin", "pinsEight", "CritBonus", modifier.Increase, 50},
	{"CastPerEcho", "spellsEchoedRecently", "Speed.spell", modifier.Increase, 30},
	{"DamagePerCry", "warcryTypes", "Damage", modifier.Increase, 0},
	{"AttackPerSpell", "castTypes", "Damage.attack", modifier.Increase, 0},
	{"AreaPerFuse", "fuseSeconds", "SkillArea", modifier.Increase, 0},
	{"AttackPerGlory", "spentGlory", "Damage.attack", modifier.Increase, 60},
	{"ImpalePerExtract", "extractedEight", "ImpaleMagnitude", modifier.Increase, 40},
	{"AttackPerMinion", "nearMinions", "Damage.attack", modifier.Increase, 80},
	{"DamagePerCombo", "spentCombo", "Damage", modifier.Increase, 40},
	{"SwordAreaPerKill", "recentKills", "SkillArea", modifier.Increase, 0},
	{"SwordSpeedPerKill", "recentKills", "Speed.attack", modifier.Increase, 0},
	{"StagDamage", "stagLeaps", "StagDamageFactor", modifier.More, 0},
	{"StagShock", "stagLeaps", "StagShockFactor", modifier.More, 0},
	{"DamagePerCurse", "selfCurses", "Damage", modifier.Increase, 0},
	{"WitherPerPoison", "necroticPoisons", "WitherOnHit", modifier.Base, 100},
	{"CrossbowPerAmmo", "ammoTypes", "Damage.attack", modifier.Increase, 0},
	{"CommandPerType", "minionTypes", "MinionCommandDamage", modifier.Increase, 0},
	{"DamagePerWarcry", "warcryCount", "Damage", modifier.Increase, 0},
	{"FirePerGrenade", "grenadeTypes", "GainFire", modifier.Base, 0},
	{"DurationPerPoison", "poisonCount", "PoisonDuration", modifier.Increase, 100},
	{"PoisonPerImpale", "enemyImpales", "PoisonMagnitude", modifier.Increase, 0},
	{"FireTakenPerSecond", "ignitedSeconds", "FireTaken", modifier.Base, 10},
	{"DurationPerFreeze", "frozenEight", "SkillDuration", modifier.Increase, 40},
	{"ShockPerBlade", "nearBlades", "ShockMagnitude", modifier.Increase, 0},
	{"RagePerBlade", "nearBlades", "RageEffect", modifier.Increase, 0},
	{"AttackPerTotem", "nearTotems", "Damage.attack", modifier.Increase, 0},
	{"RegenPerMinion", "nearMinions", "LifeRegenRate ManaRegenRate", modifier.Increase, 40},
	{"ImpalePerPoison", "necroticPoisons", "ImpaleMagnitude", modifier.Increase, 0},
	{"SpellPerAttack", "attackTypes", "Damage.spell", modifier.Increase, 0},
	{"CursePerImpale", "enemyImpales", "CurseEffect", modifier.Increase, 20},
	{"BleedPerHit", "recentHits", "BleedMagnitude", modifier.Increase, 50},
	{"HazardDamagePerSecond", "armedSeconds", "Damage", modifier.Increase, 100},
	{"HazardCritPerSecond", "armedSeconds", "CritBonus", modifier.Base, 100},
	{"OfferingPerPower", "culledPower", "OfferingEffect", modifier.Increase, 0},
}

func applyCounters(m build.Model, r *calculation.Result, e native.Encounter) {
	mods := &r.Modifiers
	for _, rule := range combatCounters {
		step := mods.Resolve(rule.source, nil).Base
		if step == 0 {
			continue
		}
		if m.Config[rule.input].Value == "" {
			missing(r, rule.input, "Для расчёта свойства укажите число событий перед действием.")
			continue
		}
		n := max(0, configured(m, rule.input, 0))
		if rule.input == "armedSeconds" {
			n = math.Floor(n)
		}
		if rule.input == "fuseSeconds" {
			n = math.Floor(mods.Resolve("FragmentDetonationTime", nil).Apply(n, modifier.Exact))
		}
		amount := step * n
		if limit := max(rule.cap, mods.Resolve(rule.source+"Cap", nil).Base); limit > 0 {
			amount = min(amount, limit)
		}
		for _, stat := range strings.Fields(rule.stats) {
			mods.Add(stat, rule.kind, amount, "tree."+rule.source)
		}
	}
	if mods.Resolve("DefencePerTotem", nil).Known && m.Config["nearTotems"].Value == "" {
		missing(r, "nearTotems", "Для защиты укажите число тотемов рядом.")
	}
	if pct := mods.Resolve("DistantArrowCrit", nil).Base; pct > 0 {
		mods.Add("CritBonus", modifier.Increase, pct*min(1, e.Distance/7), "tree.arrowDistance")
	}
	if pct := mods.Resolve("TrainingChaos", nil).Base; pct > 0 {
		mods.Add("GainChaos", modifier.Base, pct*min(mods.Resolve("TrainingLimit", nil).Base, configured(m, "trainingStacks", 0)), "tree.training")
	}
}
