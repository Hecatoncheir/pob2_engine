package application

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// CalculateNative принимает автономный документ без обращения к сессии и профилю.
func CalculateNative(data []byte, query string) (*native.Result, error) {
	// Внутри модели нулевой урон допустим. На границе JSON отличаем его от пропуска.
	var input struct {
		native.Plan
		Hit *struct {
			native.Hit
			Min *float64 `json:"min"`
			Max *float64 `json:"max"`
		} `json:"hit"`
	}
	input.Level = 1
	input.AreaLevel = 1
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		return nil, fmt.Errorf("план JSON — %w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("ожидался один план JSON")
	}
	if input.Level < 1 || input.Level > 100 {
		return nil, fmt.Errorf("уровень должен быть от 1 до 100")
	}
	if input.AreaLevel == 0 {
		return nil, fmt.Errorf("уровень области должен быть от 1 до 100")
	}
	if h := input.Hit; h != nil {
		if h.Min == nil || h.Max == nil {
			return nil, fmt.Errorf("в разделе hit укажите обе границы урона min и max")
		}
		h.Hit.Min, h.Hit.Max = *h.Min, *h.Max
		input.Plan.Hit = &h.Hit
	}
	return native.Calculate(input.Plan, query)
}
