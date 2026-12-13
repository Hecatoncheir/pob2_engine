// Package resource рассчитывает максимумы ресурсов, резерв и доступный остаток.
package resource

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

type base struct {
	Life float64
	Mana float64
}

type catalog struct {
	Rules                                map[string]Rule
	Build                                string
	Classes                              map[string]base
	LifePerLevel, ManaPerLevel           float64
	LifePerStrength, ManaPerIntelligence float64
	Sceptres                             map[string]float64
	Reservation                          map[string][]int
}

// Снимок собирает tool/client_resources.py из проверенных файлов клиента.
//
//go:embed client.json
var packed []byte

var client = readCatalog()

func readCatalog() catalog {
	var c catalog
	if err := json.Unmarshal(packed, &c); err != nil {
		panic(err)
	}
	return c
}

func SHA256() string { return fmt.Sprintf("%x", sha256.Sum256(packed)) }

func Sceptre(name string) float64 { return client.Sceptres[name] }

// Reservation возвращает стоимость для одного камня. Неизвестный уровень
// камня с резервом отличается от отсутствия резерва у обычного умения.
func Reservation(id string, level int) (int, error) {
	values, ok := client.Reservation[id]
	if !ok {
		return 0, nil
	}
	if level < 1 || level > len(values) || values[level-1] < 0 {
		return 0, fmt.Errorf("Для камня %s нет данных о резерве на уровне %d.", id, level)
	}
	return values[level-1], nil
}

func ClientBuild() string          { return client.Build }
func Reservations(id string) []int { return client.Reservation[id] }

// LeagueParameters не включает номер клиента в отпечаток правил.
func LeagueParameters() (string, []string) {
	c := client
	c.Build = ""
	data, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), []string{
		fmt.Sprintf("За уровень — %g здоровья, %g маны", c.LifePerLevel, c.ManaPerLevel),
		fmt.Sprintf("За силу — %g здоровья, за интеллект — %g маны", c.LifePerStrength, c.ManaPerIntelligence),
	}
}
