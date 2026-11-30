package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/Hecatoncheir/pob2_engine/internal/library"
)

func (r runner) library(ctx context.Context, args []string) error {
	flags := r.flags("library")
	root := flags.String("profile-dir", "", "абсолютный путь профиля PoB II")
	revision := flags.String("revision", "", "ревизия считанных метаданных")
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(r.out, "library read|write --profile-dir КАТАЛОГ [--revision SHA256]")
		return err
	}
	if len(args) == 0 || args[0] != "read" && args[0] != "write" {
		return &UsageError{Err: fmt.Errorf("нужна команда library read или library write")}
	}
	if err := parse(flags, args[1:]); err != nil {
		return err
	}
	if !filepath.IsAbs(*root) {
		return &UsageError{Err: fmt.Errorf("нужен абсолютный --profile-dir")}
	}
	if args[0] == "read" {
		value, err := library.Read(*root)
		if err != nil {
			return err
		}
		return r.write(value)
	}
	data, err := io.ReadAll(io.LimitReader(r.in, library.MaxMetadata+1))
	if err != nil {
		return err
	}
	value, err := library.Write(ctx, *root, *revision, data)
	if err != nil {
		return err
	}
	return r.write(value)
}
