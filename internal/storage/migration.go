package storage

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	bolt "go.etcd.io/bbolt"
)

func encodeWindow(c application.Change) ([]byte, error) {
	if c.State == nil {
		return nil, fmt.Errorf("отсутствует история сессии")
	}
	data, err := encode(application.Change{Result: c.Result, State: c.State})
	if len(data) > maxWindowBytes {
		return nil, &application.Error{Code: application.ResourceExhausted, Message: "история одной сборки превышает 64 МиБ"}
	}
	return data, err
}

func (s *Journal) Legacy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.legacy
}

// Перенос начинается только после полного воспроизведения старого журнала.
// Проверка резервной копии не меняет ни формат, ни содержание файла.
func (s *Journal) Migrate(ctx context.Context, changes []application.Change) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.legacy {
		return fmt.Errorf("повторный перенос журнала")
	}
	if s.db.IsReadOnly() {
		return ctx.Err()
	}
	keys := map[string]uint64{}
	err := s.db.Update(func(tx *bolt.Tx) error {
		return writeWindows(ctx, tx, changes, keys)
	})
	if err == nil {
		s.keys = keys
		s.legacy = false
	}
	return err
}

func resetJournal(tx *bolt.Tx) error {
	if err := tx.DeleteBucket(changesBucket); err != nil {
		return err
	}
	if _, err := tx.CreateBucket(changesBucket); err != nil {
		return err
	}
	meta := tx.Bucket(metadataBucket)
	if err := meta.Put(schemaKey, schemaVersion); err != nil {
		return err
	}
	return meta.Put(bytesKey, make([]byte, 8))
}

func writeWindows(ctx context.Context, tx *bolt.Tx, changes []application.Change, keys map[string]uint64) error {
	if err := resetJournal(tx); err != nil {
		return err
	}
	for _, c := range changes {
		data, err := encodeWindow(c)
		if err != nil {
			return err
		}
		if err := appendRecord(ctx, tx, data, 0); err != nil {
			return err
		}
		keys[c.Result.SessionID] = uint64(len(keys) + 1)
	}
	return ctx.Err()
}
