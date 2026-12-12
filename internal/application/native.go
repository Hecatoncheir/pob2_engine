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
	var p native.Plan
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("план JSON — %w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("ожидался один план JSON")
	}
	return native.Calculate(p, query)
}
