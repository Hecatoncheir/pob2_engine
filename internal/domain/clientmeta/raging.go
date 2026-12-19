package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed raging.json
var ragingData []byte

type RagingSpiritProfile struct {
	Build, Variety                       string
	DamagePct, AttackMS, AttackSpeedMore float64
	Basic                                CreatureSkill
}

var ragingProfile RagingSpiritProfile

func init() {
	if err := json.Unmarshal(ragingData, &ragingProfile); err != nil {
		panic(err)
	}
	if ragingProfile.Build != "27491293" || ragingProfile.DamagePct <= 0 || ragingProfile.AttackMS <= 0 || ragingProfile.Basic.ID == "" {
		panic("Нет параметров атаки неистового духа")
	}
}

func RagingSHA256() string { return fmt.Sprintf("%x", sha256.Sum256(ragingData)) }

func RagingSpirit() RagingSpiritProfile { return ragingProfile }
