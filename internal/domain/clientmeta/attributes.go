package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed attributes.json
var attributeData []byte

var supportColours map[string]string

func SupportColour(id string) (string, bool) { v, ok := supportColours[id]; return v, ok }

var activeAttributes map[string][3]int

func loadAttributes() map[string][3]int {
	var rows struct {
		SupportColours map[string]string
		Build          string
		Attributes     map[string][3]int
	}
	if err := json.Unmarshal(attributeData, &rows); err != nil {
		panic(err)
	}
	if rows.Build != ClientBuild() || len(rows.Attributes) == 0 {
		panic("Требования камней не совпадают с версией клиента")
	}
	supportColours = rows.SupportColours
	return rows.Attributes
}

func AttributeSHA256() string { return fmt.Sprintf("%x", sha256.Sum256(attributeData)) }

// Порядок в SkillGems — сила, ловкость, интеллект. Поддержек в таблице нет.
func SkillAttributes(id string) [3]int { return activeAttributes[id] }
