// Package library хранит метаданные профиля PoB II в совместимом формате.
package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/Hecatoncheir/pob2_engine/internal/privatefs"
)

const MaxMetadata = 4 << 20
const filename = "pob-builds.json"

var ErrRevision = errors.New("метаданные библиотеки уже изменились")

type Metadata struct {
	Revision string          `json:"revision"`
	Settings json.RawMessage `json:"settings"`
}

func Read(root string) (Metadata, error) {
	path := filepath.Join(root, filename)
	content, err := read(path)
	if errors.Is(err, os.ErrNotExist) {
		content, err = read(path + ".bak")
	}
	if errors.Is(err, os.ErrNotExist) {
		content, err = []byte("{}"), nil
	}
	if err != nil {
		return Metadata{}, err
	}
	return decode(content)
}

func Write(ctx context.Context, root, revision string, content []byte) (Metadata, error) {
	next, err := decode(content)
	if err != nil {
		return Metadata{}, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return Metadata{}, err
	}
	path := filepath.Join(root, filename)
	lock, err := privatefs.TryLock(path + ".lock")
	if err != nil {
		return Metadata{}, err
	}
	defer lock.Close()
	if err := write(ctx, root, path, revision, content); err != nil {
		return Metadata{}, err
	}
	return next, nil
}

func write(ctx context.Context, root, path, revision string, content []byte) error {
	current, err := Read(root)
	if revision != "" && (err != nil || revision != current.Revision) {
		return ErrRevision
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err == nil && current.Revision != "" {
		if err := replace(path+".bak", current.Settings); err != nil {
			return err
		}
	}
	return replace(path, content)
}

func read(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, MaxMetadata+1))
}

func decode(data []byte) (Metadata, error) {
	var object map[string]json.RawMessage
	if len(data) > MaxMetadata || !utf8.Valid(data) || json.Unmarshal(data, &object) != nil || object == nil {
		return Metadata{}, fmt.Errorf("ожидался JSON-объект метаданных размером до 4 МиБ")
	}
	// Компактный JSON используется в ответе CLI независимо от отступов файла.
	compact, err := json.Marshal(object)
	if err != nil {
		return Metadata{}, err
	}
	digest := sha256.Sum256(compact)
	return Metadata{Revision: hex.EncodeToString(digest[:]), Settings: compact}, nil
}

func replace(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".pob-library-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return privatefs.Replace(file.Name(), path)
}
