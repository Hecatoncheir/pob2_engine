package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/Hecatoncheir/pob2_engine/internal/privatefs"
	bolt "go.etcd.io/bbolt"
)

var (
	metadataBucket = []byte("metadata")
	changesBucket  = []byte("changes")
	schemaKey      = []byte("schema_version")
	schemaVersion  = []byte("3")
	legacyVersion  = []byte("2")
	bytesKey       = []byte("stored_bytes")
)

const maxJournalBytes = 128 << 20
const maxRecordBytes = 8 << 20
const maxWindowBytes = 64 << 20

// Journal сохраняет журнал принятых команд транзакциями bbolt с включённым Sync.
type Journal struct {
	mu       sync.Mutex
	db       *bolt.DB
	path     string
	fault    error
	closed   bool
	closeErr error
	legacy   bool
	keys     map[string]uint64
}

func Path(base, profile string) (string, error) {
	if err := privatefs.ValidateProfile(profile); err != nil {
		return "", err
	}
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Abs(filepath.Join(base, "pob2-engine", "profiles", profile, "sessions.db"))
}

func Open(ctx context.Context, base, profile string) (*Journal, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := Path(base, profile)
	if err != nil {
		return nil, err
	}
	if err := privatefs.EnsureDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	created := errors.Is(err, os.ErrNotExist)
	if err != nil && !created {
		return nil, err
	}
	if !created && (!info.Mode().IsRegular() || info.Size() == 0) {
		return nil, fmt.Errorf("некорректный файл хранилища: %s", path)
	}
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть хранилище %s: %w", path, err)
	}
	journal := &Journal{db: db, path: path}
	if err := journal.prepare(ctx, created); err != nil {
		db.Close()
		return nil, err
	}
	return journal, nil
}

func (s *Journal) Path() string { return s.path }

func (s *Journal) prepare(ctx context.Context, created bool) error {
	if created {
		err := s.db.Update(func(tx *bolt.Tx) error { return initializeJournal(ctx, tx) })
		if err != nil {
			return err
		}
	}
	return s.checkSchema(ctx)
}

func initializeJournal(ctx context.Context, tx *bolt.Tx) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if tx.Bucket(metadataBucket) != nil {
		return nil
	}
	if key, _ := tx.Cursor().First(); key != nil {
		return fmt.Errorf("неизвестный формат существующей базы")
	}
	meta, err := tx.CreateBucket(metadataBucket)
	if err != nil {
		return err
	}
	if err := meta.Put(schemaKey, schemaVersion); err != nil {
		return err
	}
	if err := meta.Put(bytesKey, make([]byte, 8)); err != nil {
		return err
	}
	_, err = tx.CreateBucket(changesBucket)
	return err
}

func (s *Journal) checkSchema(ctx context.Context) error {
	return s.db.View(func(tx *bolt.Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		meta := tx.Bucket(metadataBucket)
		if meta == nil || tx.Bucket(changesBucket) == nil {
			return fmt.Errorf("отсутствует схема хранилища сессий")
		}
		version := meta.Get(schemaKey)
		s.legacy = bytes.Equal(version, legacyVersion)
		if !s.legacy && !bytes.Equal(version, schemaVersion) {
			return fmt.Errorf("неподдерживаемая версия хранилища: %q", version)
		}
		return checkPages(tx)
	})
}

func checkPages(tx *bolt.Tx) error {
	var first error
	// Канал нужно дочитать до закрытия, пока транзакция открыта.
	for issue := range tx.Check() {
		if first == nil {
			first = issue
		}
	}
	return first
}

func (s *Journal) Load(ctx context.Context, apply func(application.Change) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := map[string]uint64{}
	err := s.db.View(func(tx *bolt.Tx) error {
		return replayJournal(ctx, tx, func(c application.Change) error {
			if (c.State == nil) != s.legacy {
				return fmt.Errorf("запись не соответствует версии хранилища")
			}
			if !s.legacy {
				keys[c.Result.SessionID] = uint64(len(keys) + 1)
			}
			return apply(c)
		})
	})
	if err == nil {
		s.keys = keys
	}
	return err
}

func replayJournal(ctx context.Context, tx *bolt.Tx, apply func(application.Change) error) error {
	bucket := tx.Bucket(changesBucket)
	cursor := bucket.Cursor()
	limit := maxWindowBytes
	if bytes.Equal(tx.Bucket(metadataBucket).Get(schemaKey), legacyVersion) {
		limit = maxRecordBytes
	}
	var sequence, logicalBytes uint64
	for key, value := cursor.First(); key != nil; key, value = cursor.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		sequence++
		logicalBytes += uint64(len(value))
		if len(value) > limit || logicalBytes > maxJournalBytes {
			return fmt.Errorf("журнал превышает ограничения размера")
		}
		if err := replayRecord(key, value, sequence, apply); err != nil {
			return err
		}
	}
	if err := checkJournalTotals(tx, sequence, logicalBytes); err != nil {
		return err
	}
	return ctx.Err()
}

func checkJournalTotals(tx *bolt.Tx, sequence, logicalBytes uint64) error {
	if sequence != tx.Bucket(changesBucket).Sequence() {
		return fmt.Errorf("не совпадает счётчик команд хранилища")
	}
	stored := tx.Bucket(metadataBucket).Get(bytesKey)
	if len(stored) != 8 || binary.BigEndian.Uint64(stored) != logicalBytes {
		return fmt.Errorf("не совпадает размер журнала")
	}
	return nil
}

func replayRecord(key, value []byte, sequence uint64, apply func(application.Change) error) error {
	if len(key) != 8 || binary.BigEndian.Uint64(key) != sequence {
		return fmt.Errorf("нарушен порядок команд хранилища")
	}
	change, err := decode(value)
	if err != nil {
		return fmt.Errorf("повреждена команда %d: %w", sequence, err)
	}
	if err := apply(change); err != nil {
		return fmt.Errorf("не удалось восстановить команду %d: %w", sequence, err)
	}
	return nil
}

func encode(change application.Change) ([]byte, error) {
	payload, err := json.Marshal(change)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(payload)
	return append(digest[:], payload...), nil
}

func decode(value []byte) (application.Change, error) {
	var change application.Change
	if len(value) <= sha256.Size {
		return change, fmt.Errorf("неполная запись")
	}
	payload := value[sha256.Size:]
	digest := sha256.Sum256(payload)
	if !bytes.Equal(digest[:], value[:sha256.Size]) {
		return change, fmt.Errorf("не совпадает контрольная сумма")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&change); err != nil {
		return change, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return change, fmt.Errorf("лишние данные записи")
	}
	return change, nil
}

func (s *Journal) Append(ctx context.Context, change application.Change) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := encodeWindow(change)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.fault != nil {
		return fmt.Errorf("запись заблокирована до перезапуска: %w", s.fault)
	}
	if s.legacy || s.keys == nil {
		return fmt.Errorf("хранилище не готово к записи")
	}
	id := change.Result.SessionID
	seq := s.keys[id]
	err = s.db.Update(func(tx *bolt.Tx) error { return appendRecord(ctx, tx, data, seq) })
	if err == nil && seq == 0 {
		s.keys[id] = uint64(len(s.keys)) + 1
	}
	var commandError *application.Error
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && !errors.As(err, &commandError) {
		s.fault = err
	}
	return err
}

func appendRecord(ctx context.Context, tx *bolt.Tx, data []byte, sequence uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bucket := tx.Bucket(changesBucket)
	meta := tx.Bucket(metadataBucket)
	stored := meta.Get(bytesKey)
	if len(stored) != 8 {
		return fmt.Errorf("нет счётчика размера журнала")
	}
	key, oldSize, err := recordKey(bucket, sequence)
	if err != nil {
		return err
	}
	size := binary.BigEndian.Uint64(stored)
	if size < oldSize || size > maxJournalBytes {
		return fmt.Errorf("неверный размер журнала")
	}
	total := size - oldSize + uint64(len(data))
	if total > maxJournalBytes {
		return &application.Error{Code: application.ResourceExhausted, Message: "суммарный размер сохранённых сборок превышает 128 МиБ"}
	}
	if err := bucket.Put(key, data); err != nil {
		return err
	}
	counter := make([]byte, 8)
	binary.BigEndian.PutUint64(counter, total)
	if err := meta.Put(bytesKey, counter); err != nil {
		return err
	}
	return ctx.Err()
}

func (s *Journal) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closeErr = s.db.Close()
		s.closed = true
	}
	return s.closeErr
}

func recordKey(bucket *bolt.Bucket, sequence uint64) ([]byte, uint64, error) {
	insert := sequence == 0
	if insert {
		var err error
		sequence, err = bucket.NextSequence()
		if err != nil {
			return nil, 0, err
		}
	}
	key := binary.BigEndian.AppendUint64(nil, sequence)
	old := bucket.Get(key)
	if (old == nil) != insert {
		return nil, 0, fmt.Errorf("нарушена нумерация сессий")
	}
	return key, uint64(len(old)), nil
}
