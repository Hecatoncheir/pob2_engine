package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

func (r runner) audit(ctx context.Context, args []string) error {
	flags := r.flags("audit")
	path := flags.String("file", "-", "JSON с XML, показателями и допусками")
	if err := parse(flags, args); err != nil {
		return err
	}
	raw, err := r.readInput(ctx, *path)
	if err != nil {
		return err
	}
	var in engine.AuditInput
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&in); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("ожидается один запрос сверки")
	}
	result, err := engine.Audit(ctx, in)
	if err != nil {
		return err
	}
	return r.write(result)
}
