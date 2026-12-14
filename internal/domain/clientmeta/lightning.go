package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

//go:embed lightning.json
var lightningTables []byte

// Для дополнительных попаданий таблица хранит границы урона и базовый шанс крита.
var lightning struct {
	Blink                 map[int]float64
	Flasks                map[string]string
	Storm, Living, Static map[int][3]float64
	Mana                  map[int]float64
}

func init() {
	if err := json.Unmarshal(lightningTables, &lightning); err != nil {
		panic(err)
	}
}

func LightningSHA256() string         { return fmt.Sprintf("%x", sha256.Sum256(lightningTables)) }
func Flasks() map[string]string       { return maps.Clone(lightning.Flasks) }
func BlinkCooldown(level int) float64 { return lightning.Blink[level] }
func StormHit(level int) [3]float64   { return lightning.Storm[level] }
func LivingHit(level int) [3]float64  { return lightning.Living[level] }
func StaticHit(level int) [3]float64  { return lightning.Static[level] }
func RemnantMana(level int) float64   { return lightning.Mana[level] }
func HasTag(skill, tag string) bool   { return slices.Contains(data.Tags[skill], tag) }

// Grantedeffectstatsets и KeywordPopups, снимок 27353744.
// Множители затрат и ограничения совместимости остаются в основной таблице.
func lightningSupports(rules map[string]Support) {
	for id, effects := range map[string]map[string]float64{
		"Gems/SupportGemLightningMastery":   {"lightningLevel": 1},
		"Gems/SupportGemUnleash":            {"seals": 2, "sealInterval": 200, "repeatDamage": -50},
		"Gems/SupportGemCoursingCurrentTwo": {"wetShock": 1, "spreadShock": 50},
		"Gems/SupportGemLightningExposure":  {"shockExposure": 8},
		"Gem/SupportGemStripAway":           {"exposure": 30},
		"Gems/SupportGemShockSiphon":        {"shockKill": 4},
		"Gems/SupportGemElementalFocus":     {"elemental": 25, "noElementalAilments": 1},
		"Gems/SupportGemMagnifiedEffectTwo": {"area": 45},
		"Gems/SupportGemClarity":            {"clarity": 30},
		"Gem/SupportGemInterlude":           {"remnant": 25},
		"Gem/SupportGemLivingLightning":     {"living": 5},
		"Gem/SupportGemLivingLightningTwo":  {"living": 8},
		"Gem/SupportGemStaticShocks":        {"static": 5},
	} {
		key := "Metadata/Items/" + id
		if rule, ok := rules[key]; ok && len(rule.Effects) == 0 {
			rule.Effects = effects
			rules[key] = rule
		}
	}
}
