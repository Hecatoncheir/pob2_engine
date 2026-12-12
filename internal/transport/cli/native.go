package cli

import (
	"context"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
)

func (r runner) native(ctx context.Context, args []string) error {
	flags := r.flags("native")
	path := flags.String("file", "-", "план JSON, по умолчанию читается из stdin")
	query := flags.String("search", "", "имя, идентификатор или номер позиции дерева")
	if err := parse(flags, args); err != nil {
		return err
	}
	data, err := r.readInput(ctx, *path)
	if err != nil {
		return err
	}
	return r.nativeResult(data, *query)
}

func (r runner) nativeResult(data []byte, query string) error {
	result, err := application.CalculateNative(data, query)
	if err != nil {
		return &UsageError{Err: err}
	}
	if err := r.write(result); err != nil {
		return err
	}
	if result.Status == "partial" {
		return &ResultStatusError{Status: result.Status}
	}
	return nil
}
