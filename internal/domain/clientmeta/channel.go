package clientmeta

import (
	_ "embed"
	"encoding/json"
)

//go:embed channel.json
var channelData []byte

type PerfectionRule struct {
	Seconds, More float64
	Limit         int
}

var channels struct {
	Client               string
	Perfection           PerfectionRule
	PlayerStunDurationMS int
	Costs                map[string]struct {
		Type   string
		Levels map[int]float64
	}
}

func init() {
	if err := json.Unmarshal(channelData, &channels); err != nil {
		panic(err)
	}
	if channels.Client != "27491293" || channels.Perfection.Limit <= 0 || channels.Perfection.Seconds <= 0 || channels.PlayerStunDurationMS <= 0 {
		panic("Неизвестный снимок затрат поддерживаемых умений")
	}
}

func Perfection() PerfectionRule { return channels.Perfection }

func PlayerStunDuration() float64 { return float64(channels.PlayerStunDurationMS) / 1000 }

func ManaPerMinute(id string, level int) float64 {
	v := channels.Costs[id]
	if v.Type != "ManaPerMinute" {
		return 0
	}
	return v.Levels[level]
}

func TimedWeapon(id string) string {
	switch id {
	case "SnipePlayer", "PerfectSquallPlayer":
		return "bow"
	case "PerfectStrikePlayer":
		return "mace"
	case "GatheringStormPlayer":
		return "staff"
	}
	return ""
}
