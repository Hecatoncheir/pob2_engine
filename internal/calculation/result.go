// Package calculation определяет результаты и интерфейс расчёта.
package calculation

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// LocalPoBDataID обозначает расчёт из явно выбранного каталога PoB.
const LocalPoBDataID = "pob-lua-local"

// GrantedSkill описывает доступность умения, а не применение его эффекта.
type GrantedSkill struct {
	Position int    `json:"position"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    int    `json:"group,omitempty"`
	Choice   bool   `json:"choice,omitempty"`
}

type Result struct {
	// Подробная хронология передаётся только в отчёте мастерской. Снимки сессии имеют отдельную схему.
	CombatLog   *CombatLog         `json:"-"`
	Granted     []GrantedSkill     `json:"grantedSkills,omitempty"`
	Status      string             `json:"status"`
	DataID      string             `json:"data_id"`
	DataSHA256  string             `json:"data_sha256"`
	PoBCommit   string             `json:"pob_commit"`
	InputSHA256 string             `json:"input_sha256"`
	Skill       string             `json:"skill"`
	Mode        string             `json:"mode"`
	Stats       map[string]float64 `json:"stats"`
	Modifiers   modifier.List      `json:"modifiers"`
	Issues      []build.Issue      `json:"issues"`
}
