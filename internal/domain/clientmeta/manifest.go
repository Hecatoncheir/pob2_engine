package clientmeta

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

type WeaponEcho struct {
	Source, Hit        string
	CooldownMS, Attack float64
	Stats              map[string]float64
}

//go:embed manifest.json
var echoData []byte
var echoes struct {
	Build       string
	Variants    map[string]WeaponEcho
	Reservation map[string]map[int]float64
}

func init() {
	if json.Unmarshal(echoData, &echoes) != nil || echoes.Build != "27491293" || len(echoes.Variants) != 7 {
		panic("Неизвестный снимок атак Призыва оружия")
	}
}
func Echo(kind string) (WeaponEcho, bool) { a, ok := echoes.Variants[kind]; return a, ok }
func ManifestSHA256() string              { return fmt.Sprintf("%x", sha256.Sum256(echoData)) }

// Множитель резерва хранится отдельно от оплаты применения умения.
func ReservationBonus(id string, level int) float64 {
	actions := Actions(id)
	if len(actions) != 1 {
		return 0
	}
	if pct := echoes.Reservation[actions[0].Root.ID][level]; pct > 0 {
		return pct - 100
	}
	return 0
}
