package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
)

type CoverageBuildInput struct {
	XML string `json:"xml"`
}

type BuildCoverage struct {
	Schema     int                `json:"schema"`
	Input      string             `json:"input"`
	Version    league.Version     `json:"version"`
	Class      string             `json:"class"`
	Ascendancy string             `json:"ascendancy"`
	Level      int                `json:"level"`
	WeaponSet  int                `json:"weaponSet"`
	Stats      map[string]float64 `json:"stats"`
	ByCode     map[string]int     `json:"byCode"`
	BySource   map[string]int     `json:"bySource"`
	Issues     []build.Issue      `json:"issues"`
}

func CheckCoverage(ctx context.Context, in CoverageBuildInput) (BuildCoverage, error) {
	audit, err := Audit(ctx, AuditInput{XML: in.XML})
	if err != nil {
		return BuildCoverage{}, err
	}
	return summarizeCoverage(audit), nil
}

func summarizeCoverage(a AuditReport) BuildCoverage {
	r := BuildCoverage{Schema: 1, Input: a.Input, Version: LeagueVersion(), Class: a.Class, Ascendancy: a.Ascendancy, Level: a.Level, WeaponSet: a.WeaponSet,
		Stats: map[string]float64{}, ByCode: map[string]int{}, BySource: map[string]int{}, Issues: []build.Issue{}}
	for _, k := range []string{"Life", "Mana", "Spirit", "EnergyShield", "Armour", "Evasion", "FireResist", "ColdResist", "LightningResist", "ChaosResist", "HitDPS", "FullDPS"} {
		if v, ok := a.Stats[k]; ok {
			r.Stats[k] = v
		}
	}
	seen := map[build.Issue]bool{}
	for _, i := range a.Issues {
		if seen[i] {
			continue
		}
		seen[i] = true
		r.ByCode[i.Code]++
		source, _, _ := strings.Cut(i.Path, ".")
		if source == "" {
			source = "other"
		}
		r.BySource[source]++
		r.Issues = append(r.Issues, i)
	}
	slices.SortFunc(r.Issues, compareIssue)
	return r
}

func compareIssue(a, b build.Issue) int {
	if a.Code != b.Code {
		return strings.Compare(a.Code, b.Code)
	}
	if a.Path != b.Path {
		return strings.Compare(a.Path, b.Path)
	}
	return strings.Compare(a.Message, b.Message)
}
