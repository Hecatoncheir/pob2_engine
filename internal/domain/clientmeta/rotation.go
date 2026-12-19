package clientmeta

import "slices"

type Minion struct {
	Special                     Special
	Variety                     string
	DamagePct, AttackMS, CastMS float64
	Quality                     map[string]float64
}

type SummonRules struct {
	Levels               map[int]int
	Damage               []float64
	AlwaysHit, CritBonus float64
}

type Trigger struct {
	CursesOnly                                                                                     bool
	Kill, Stun, Heavy, Melee, Metre, Stunned, Hit, Charm, ShieldCost, MinionCost, CastMS, ManaCost float64
	Element                                                                                        string
	Increase, Cap                                                                                  float64
	Free                                                                                           bool
	MSPerEnergy, Damage, Critical, Ignite, Shock, Freeze, Block, Channel, Loss                     float64
	Gain                                                                                           map[int]float64
	Quality                                                                                        map[string]float64
}

func Summons() SummonRules            { return data.SummonRules }
func Summon(id string) (Minion, bool) { v, ok := data.Minions[id]; return v, ok }
func Automatic(id string) (Trigger, bool) {
	v, ok := data.Triggers[id]
	if ok {
		return v, true
	}
	return actionTrigger(id)
}
func TriggerableSpell(id string) bool {
	tags := data.Tags[id]
	return slices.Contains(tags, "Triggerable") && slices.Contains(tags, "Spell") && !slices.Contains(tags, "Meta")
}

type Special struct {
	Kind                        string
	CooldownMS, CastMS, CloudMS float64
	Hit, Wave, Cloud, Explosion float64
	RageOnHit, SpeedPerRage     float64
	Mana                        map[int]float64
}

type RecoveryRules struct {
	LeechCap, LeechSeconds              float64
	ChargeLimit, ChargeSeconds          float64
	RageDamage, RageLimit, RageInterval float64
	EstimatedResistance                 []float64
}

type ChargeSkill struct {
	CastMS                                   float64
	Damage                                   map[int][2]float64
	Kind                                     string
	Repeats, RepeatSpeed, Charged, PerCharge float64
	CooldownMS                               map[int]float64
	Grants                                   []float64
}

func Recovery() RecoveryRules            { return data.RecoveryRules }
func ChargeAction(id string) ChargeSkill { return data.ChargeSkills[id] }
func IsSpell(id string) bool             { return slices.Contains(data.Tags[id], "Spell") }
