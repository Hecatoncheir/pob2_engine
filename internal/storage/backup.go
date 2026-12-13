package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/privatefs"
	bolt "go.etcd.io/bbolt"
)

type Verification struct {
	Path         string `json:"path"`
	Schema       string `json:"schema"`
	Records      uint64 `json:"records"`
	LogicalBytes uint64 `json:"logical_bytes"`
}

type contextWriter struct {
	ctx    context.Context
	writer io.Writer
}

func (w contextWriter) Write(data []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.writer.Write(data)
}

// Backup не перезаписывает существующий файл и подтверждает успех после Sync.
func (s *Journal) Backup(ctx context.Context, path string) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return err
	}
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	info, err := output.Stat()
	if err != nil {
		output.Close()
		return err
	}
	success := false
	defer func() {
		output.Close()
		if !success {
			if current, statErr := os.Lstat(path); statErr == nil && os.SameFile(info, current) {
				_ = os.Remove(path)
			}
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.db.View(func(tx *bolt.Tx) error { _, err := tx.WriteTo(contextWriter{ctx: ctx, writer: output}); return err }); err != nil {
		return err
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	success = true
	return nil
}

func openReadOnly(ctx context.Context, path string) (*Journal, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 512<<20 {
		return nil, fmt.Errorf("неверный файл резервной копии")
	}
	db, err := bolt.Open(path, 0600, &bolt.Options{ReadOnly: true, Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	journal := &Journal{db: db, path: path}
	if err := journal.verifyBackup(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return journal, nil
}

func (s *Journal) verifyBackup(ctx context.Context) error {
	if err := s.checkSchema(ctx); err != nil {
		return err
	}
	_, err := application.OpenService(ctx, s)
	return err
}

func (s *Journal) verification() (Verification, error) {
	result := Verification{Path: s.path}
	err := s.db.View(func(tx *bolt.Tx) error {
		result.Schema = string(tx.Bucket(metadataBucket).Get(schemaKey))
		result.Records = tx.Bucket(changesBucket).Sequence()
		return tx.Bucket(changesBucket).ForEach(func(_, value []byte) error { result.LogicalBytes += uint64(len(value)); return nil })
	})
	return result, err
}

// Verify проверяет физическую структуру, суммы, порядок команд и восстановление состояния.
func Verify(ctx context.Context, path string) (Verification, error) {
	journal, err := openReadOnly(ctx, path)
	if err != nil {
		return Verification{}, err
	}
	defer journal.Close()
	return journal.verification()
}

// Restore создаёт новый профиль; имеющаяся база никогда не перезаписывается.
func Restore(ctx context.Context, source, base, profile string) (Verification, error) {
	target, err := Path(base, profile)
	if err != nil {
		return Verification{}, err
	}
	if _, err := os.Lstat(target); err == nil {
		return Verification{}, fmt.Errorf("база профиля уже существует")
	} else if !os.IsNotExist(err) {
		return Verification{}, err
	}
	journal, err := openReadOnly(ctx, source)
	if err != nil {
		return Verification{}, err
	}
	defer journal.Close()
	if err := privatefs.EnsureDir(filepath.Dir(target)); err != nil {
		return Verification{}, err
	}
	if err := journal.Backup(ctx, target); err != nil {
		return Verification{}, err
	}
	result, err := journal.verification()
	result.Path = target
	return result, err
}
