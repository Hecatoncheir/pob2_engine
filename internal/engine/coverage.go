package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Каталог содержит и служебные записи. Здесь измеряется наличие
// исходных параметров, а не процент проверенных игровых механик.
type CatalogCoverage struct {
	Version        league.Version      `json:"version"`
	Tree           native.TreeCoverage `json:"tree"`
	Daggers        native.TreeCoverage `json:"daggers"`
	Traps          native.TreeCoverage `json:"traps"`
	Items          int                 `json:"items"`
	WeaponBases    int                 `json:"weaponBases"`
	DefenceBases   int                 `json:"defenceBases"`
	Skills         int                 `json:"skills"`
	WithActions    int                 `json:"withActions"`
	WithDamage     int                 `json:"withBaseDamage"`
	Supports       int                 `json:"supports"`
	WithRules      int                 `json:"withRules"`
	WithEffects    int                 `json:"withNumericEffects"`
	VerifiedInGame bool                `json:"verifiedInGame"`
}

func CatalogReport() (CatalogCoverage, error) {
	r := CatalogCoverage{Version: LeagueVersion()}
	c, err := New()
	if err != nil {
		return r, err
	}
	r.Tree, err = native.ScanTree(native.Conditions{})
	if err != nil {
		return r, err
	}
	r.Traps, err = native.ScanTree(native.Conditions{"linkedHazard": true})
	if err != nil {
		return r, err
	}
	r.Daggers, err = native.ScanTree(native.Conditions{"dagger": true})
	for _, g := range c.Gems {
		r.gem(g)
	}
	for _, it := range c.Items {
		r.item(it)
	}
	return r, err
}

func (r *CatalogCoverage) gem(g gem) {
	if !g.Support {
		r.Skills++
		if len(clientmeta.Actions(g.ID)) > 0 {
			r.WithActions++
		}
		if len(g.Damage) > 0 || len(clientmeta.Attacks(g.ID)) > 0 {
			r.WithDamage++
		}
		return
	}
	r.Supports++
	if rule, ok := clientmeta.SupportFor(g.ID); ok {
		r.WithRules++
		if len(rule.Effects) > 0 || mappedSupport(g.ID) {
			r.WithEffects++
		}
	}
}

func (r *CatalogCoverage) item(it baseItem) {
	r.Items++
	if it.Weapon[2] > 0 {
		r.WeaponBases++
	}
	if it.Defence != [3]float64{} {
		r.DefenceBases++
	}
}
