package gamedata

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
)

// Нулевой ранг огранки бывает и у доступных камней из других источников.
// Учитываем только подтверждённые в примечаниях GGG идентификаторы.
//
//go:embed unobtainable.json
var availabilityData []byte

var unobtainable struct {
	Version      string
	Gems         map[string]string
	Replacements map[string]string
}

func init() {
	if err := json.Unmarshal(availabilityData, &unobtainable); err != nil {
		panic(err)
	}
}

// UnobtainableReason отделяет доступность в текущей лиге от наличия записи в клиенте.
func UnobtainableReason(id string) string {
	name, ok := unobtainable.Gems[id]
	if !ok {
		return ""
	}
	replacement := unobtainable.Replacements[id]
	if replacement == name {
		return fmt.Sprintf("Старый вариант «%s» больше нельзя получить с версии %s. Выберите «%s» заново в каталоге.", name, unobtainable.Version, replacement)
	}
	reason := fmt.Sprintf("Камень «%s» больше нельзя получить с версии %s.", name, unobtainable.Version)
	if replacement != "" {
		reason += fmt.Sprintf(" Доступная замена — «%s».", replacement)
	}
	return reason
}

// AvailabilityDigest учитывает список исключений при сверке редакций.
func AvailabilityDigest() string {
	return fmt.Sprintf("%x", sha256.Sum256(availabilityData))
}
