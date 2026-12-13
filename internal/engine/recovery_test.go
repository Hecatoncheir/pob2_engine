package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestRecoveryReference(t *testing.T) {
	var ref struct {
		Client, Tree, Formula, Class string
		Level                        int
		Tolerance                    float64
		Conditions                   map[string]string
		Cases                        []struct {
			Gem      string
			Config   map[string]string
			Expected map[string]float64
		}
	}
	raw, err := os.ReadFile("../../testdata/native/recovery.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	v := LeagueVersion()
	if ref.Client != v.Client || ref.Tree != v.Tree || ref.Formula != formulaVersion || ref.Tolerance != 1e-9 || len(ref.Cases) == 0 {
		t.Fatal("Проверьте версию и точность расчёта", v)
	}
	for _, tc := range ref.Cases {
		t.Run(tc.Gem, func(t *testing.T) {
			w, m := rotationModel(t)
			m.Class, m.Level = ref.Class, ref.Level
			g := rotationGem("SkillGem"+tc.Gem, 10)
			w.Gems = append(w.Gems, gem{ID: g.ID})
			m.Groups[0].Gems[0] = g
			m.Config = map[string]build.ConfigValue{}
			for _, cfg := range []map[string]string{ref.Conditions, tc.Config} {
				for k, v := range cfg {
					m.Config[k] = build.ConfigValue{Value: v}
				}
			}
			checkValues(t, modelResult(t, w, m), tc.Expected)
		})
	}
}

func TestLeechOverlap(t *testing.T) {
	p := poolBudget{cap: 100, regen: 2}
	d := native.SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100}}
	src := native.LeechSource{All: 10, Speed: 1, Amount: 1}
	p.leech(0, d, src, 0)
	p.refill(0, .5)
	p.leech(.5, d, src, 50)
	p.refill(.5, 2)
	// Первую секунду действует 10/с, ещё полсекунды 5/с, регенерация всё время 2/с.
	if p.generated != 15 || p.restored != 12.5 || p.current != 16.5 {
		t.Fatal(p)
	}
}

func TestLeechFullPool(t *testing.T) {
	d := native.SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100}}
	for _, retain := range []bool{false, true} {
		p := poolBudget{cap: 10, current: 8}
		p.leech(0, d, native.LeechSource{All: 10, Speed: 1, Amount: 1, Retain: retain}, 0)
		p.refill(0, .5)
		p.spend(6)
		p.refill(.5, 1)
		if p.current != map[bool]float64{false: 4, true: 9}[retain] {
			t.Fatal(retain, p)
		}
	}
}

func TestLeechPerHit(t *testing.T) {
	// Обычное попадание на 30 000 и критическое на 60 000. Предел 40 000
	// даёт в среднем 35 000. Физическая доля равна одной трети.
	d := native.SkillDamage{Stats: map[string]float64{"PhysicalAverage": 15000, "FireAverage": 30000, "CritChance": 50, "CritBonus": 100, "HitChance": 75}}
	src := native.LeechSource{Physical: 10, Speed: 1, Amount: 1}
	if v := d.LeechHit(src, 50); v != 437.5 {
		t.Fatal(v)
	}
	src.Elemental = true
	if v := d.LeechHit(src, 50); v != 875 {
		t.Fatal(v)
	}
}

func TestChargeRefresh(t *testing.T) {
	p := chargePool{limit: 3, duration: 15}
	p.add(0, 3)
	p.add(14, 1)
	p.advance(15)
	if p.current != 3 || p.wasted != 1 {
		t.Fatal(p)
	}
	p.advance(29)
	if p.expired != 3 || p.current != 0 {
		t.Fatal(p)
	}
}
