package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed chain_times.json
var chainTimes []byte

type actionTimes struct {
	Cast   int
	Costs  []string
	Levels map[int][]int
}

var schedule struct {
	Build      string
	ShieldCrit map[string]map[int]float64
	Times      map[string]actionTimes
}

func loadChainTimes() {
	if err := json.Unmarshal(chainTimes, &schedule); err != nil {
		panic(err)
	}
	if schedule.Build != data.Build || len(schedule.Times) == 0 {
		panic("Версия времени действий не совпадает с версией клиента")
	}
	for _, v := range schedule.Times {
		for _, row := range v.Levels {
			if len(row) != 3+len(v.Costs) {
				panic("Неполная строка стоимости действия")
			}
		}
	}
}

func ChainTimeSHA256() string { return fmt.Sprintf("%x", sha256.Sum256(chainTimes)) }

type ActionTime struct {
	Cast, Base, Added, Speed float64
	Cost                     map[string]float64
}

// У дочернего действия собственные затраты. Отсутствующая строка уровня
// означает отсутствие изменений базового времени и нулевую стоимость.
func (a Action) Timing(level int) ActionTime {
	entry := schedule.Times[a.ID]
	t := ActionTime{Cast: float64(entry.Cast) / 1000}
	row, ok := entry.Levels[level]
	if !ok {
		return t
	}
	t.Base, t.Speed, t.Added = float64(row[0])/1000, float64(row[1]), float64(row[2])/1000
	t.Cost = make(map[string]float64, len(entry.Costs))
	for i, k := range entry.Costs {
		t.Cost[k] = float64(row[3+i])
	}
	return t
}

// ShieldCrit возвращает шанс из столбца второй руки таблицы уровней.
func (p Part) ShieldCrit(level int) float64 { return float64(schedule.ShieldCrit[p.ID][level]) / 100 }
