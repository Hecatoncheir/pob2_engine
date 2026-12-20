package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed undead.json
var undeadData []byte

const (
	SpectreGem = "Metadata/Items/Gems/SkillGemSummonSpectre"
	HuskGem    = "Metadata/Items/Gems/SkillGemRaiseHusk"
	ClericGem  = "Metadata/Items/Gems/SkillGemSkeletalCleric"
	BruteGem   = "Metadata/Items/Gems/SkillGemSkeletalBrute"
)

type Undead struct {
	Companion
	LifePct float64
}

var undead struct {
	Bone, Beetle        CreatureSkill
	HoundLifePct        float64
	Build               string
	Life                []float64
	Healing             map[int]float64
	CastMS              float64
	Husk, Cleric, Brute Undead
}

func loadUndead() {
	if err := json.Unmarshal(undeadData, &undead); err != nil {
		panic(err)
	}
	if undead.Build != data.Build || len(undead.Life) != 100 || len(undead.Healing) != 40 || undead.CastMS <= 0 {
		panic("Не совпадают данные призыва нежити")
	}
	for _, p := range []Undead{undead.Husk, undead.Cleric, undead.Brute} {
		if p.Basic.ID == "" || p.Command.ID == "" || p.LifePct <= 0 || p.AttackMS <= 0 {
			panic("Неполное описание нежити")
		}
	}
}
func UndeadSHA256() string            { return fmt.Sprintf("%x", sha256.Sum256(undeadData)) }
func ClericHealing(level int) float64 { return undead.Healing[level] / 60 }
func AllyLife(level int) float64 {
	if level < 1 || level > len(undead.Life) {
		return 0
	}
	return undead.Life[level-1]
}

func UndeadFor(id string) Undead {
	switch id {
	case HuskGem:
		return undead.Husk
	case ClericGem:
		return undead.Cleric
	case BruteGem:
		return undead.Brute
	}
	return Undead{}
}

func Summon(id string) (Minion, bool) {
	if id == SpectreGem {
		return Minion{}, true
	}
	if v, ok := data.Minions[id]; ok {
		return v, true
	}
	switch id {
	case HuskGem:
		p := undead.Husk
		return Minion{Variety: p.Variety, DamagePct: p.DamagePct, AttackMS: p.AttackMS, CastMS: undead.CastMS}, true
	case ClericGem:
		return Minion{Variety: undead.Cleric.Variety}, true
	}
	return Minion{}, false
}
func HoundLifePct() float64      { return undead.HoundLifePct }
func BoneBlast() CreatureSkill   { return undead.Bone }
func BeetleBlast() CreatureSkill { return undead.Beetle }
