package restore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"svcctl/internal/launchd"
)

type Record struct {
	Target     launchd.Target `json:"target"`
	PlistPath  string         `json:"plist_path"`
	WasEnabled bool           `json:"was_enabled"`
	WasRunning bool           `json:"was_running"`
	SavedAt    time.Time      `json:"saved_at"`
}

func (r Record) LaunchdRecord() launchd.RestoreRecord {
	return launchd.RestoreRecord{
		Target:     r.Target,
		PlistPath:  r.PlistPath,
		WasEnabled: r.WasEnabled,
		WasRunning: r.WasRunning,
	}
}

type Store struct {
	Path string
	ops  *fileOps
}

func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "svcctl", "restore.json"), nil
}

func New(path string) *Store {
	return &Store{Path: path}
}

func (s *Store) Put(record Record) error {
	return s.PutContext(context.Background(), record)
}

// PutContext abandons a pending save if canceled before the atomic replacement.
func (s *Store) PutContext(ctx context.Context, record Record) error {
	if err := validateTarget(record.Target); err != nil {
		return err
	}
	_, err := s.update(ctx, func(records map[string]Record) bool {
		key := record.Target.Key()
		record.SavedAt = time.Now().UTC()
		// A second save of identical state still needs its own identity.
		if previous := records[key].SavedAt; !record.SavedAt.After(previous) {
			record.SavedAt = previous.Add(time.Nanosecond)
		}
		records[key] = record
		return true
	})
	return err
}

// Get reads a complete snapshot without creating any files or directories.
func (s *Store) Get(target launchd.Target) (Record, bool, error) {
	if err := validateTarget(target); err != nil {
		return Record{}, false, err
	}
	records, err := s.load()
	if err != nil {
		return Record{}, false, err
	}
	record, ok := records[target.Key()]
	return record, ok, nil
}

func (s *Store) Delete(target launchd.Target) error {
	if err := validateTarget(target); err != nil {
		return err
	}
	_, err := s.update(context.Background(), func(records map[string]Record) bool {
		_, exists := records[target.Key()]
		delete(records, target.Key())
		return exists
	})
	return err
}

// DeleteIfUnchanged only removes the exact record read before a restore.
// A missing or replaced record returns false without rewriting the file.
func (s *Store) DeleteIfUnchanged(expected Record) (bool, error) {
	return s.DeleteIfUnchangedContext(context.Background(), expected)
}

// DeleteIfUnchangedContext keeps the restore point if cleanup is canceled.
func (s *Store) DeleteIfUnchangedContext(ctx context.Context, expected Record) (bool, error) {
	if err := validateTarget(expected.Target); err != nil {
		return false, err
	}
	return s.update(ctx, func(records map[string]Record) bool {
		key := expected.Target.Key()
		current, ok := records[key]
		if !ok || current.LaunchdRecord() != expected.LaunchdRecord() || !current.SavedAt.Equal(expected.SavedAt) {
			return false
		}
		delete(records, key)
		return true
	})
}

// Never hold this lock while running launchctl or waiting for authorization.
func (s *Store) update(ctx context.Context, change func(map[string]Record) bool) (bool, error) {
	if s.Path == "" {
		return false, errors.New("missing restore path")
	}
	unlock, err := lockFile(ctx, s.Path+".lock", true)
	if err != nil {
		return false, err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	records, err := s.load()
	if err != nil {
		return false, err
	}
	if !change(records) {
		return false, nil
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err == nil {
		err = s.replace(ctx, append(data, '\n'))
	}
	if err != nil {
		return false, fmt.Errorf("save %s: %w", s.Path, err)
	}
	return true, nil
}

func (s *Store) load() (map[string]Record, error) {
	if s.Path == "" {
		return nil, errors.New("missing restore path")
	}
	data, err := os.ReadFile(s.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]Record{}, nil
		}
		return nil, err
	}
	records, err := decodeRecords(data)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", s.Path, err)
	}
	return records, nil
}

func validateTarget(target launchd.Target) error {
	if target.Domain != launchd.DomainUser && target.Domain != launchd.DomainSystem {
		return fmt.Errorf("invalid target.Domain %d", target.Domain)
	}
	if strings.TrimSpace(target.Label) == "" || !utf8.ValidString(target.Label) {
		return errors.New("invalid target.Label")
	}
	return nil
}

func decodeRecords(data []byte) (map[string]Record, error) {
	// DomainUser and false are valid values. Decode with pointers so a missing
	// field or JSON null cannot silently become a legitimate restore state.
	var raw map[string]struct {
		Target struct {
			Label  string
			Domain *launchd.Domain
		} `json:"target"`
		PlistPath  *string   `json:"plist_path"`
		WasEnabled *bool     `json:"was_enabled"`
		WasRunning *bool     `json:"was_running"`
		SavedAt    time.Time `json:"saved_at"`
	}
	if !utf8.Valid(data) {
		return nil, errors.New("invalid UTF-8")
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("expected an object, got null")
	}
	records := make(map[string]Record, len(raw))
	for key, r := range raw {
		switch {
		case r.Target.Domain == nil:
			return nil, fmt.Errorf("%s: missing target.Domain", key)
		case r.PlistPath == nil:
			return nil, fmt.Errorf("%s: missing plist_path", key)
		case r.WasEnabled == nil:
			return nil, fmt.Errorf("%s: missing was_enabled", key)
		case r.WasRunning == nil:
			return nil, fmt.Errorf("%s: missing was_running", key)
		case r.SavedAt.IsZero():
			return nil, fmt.Errorf("%s: missing saved_at", key)
		}
		target := launchd.Target{Label: r.Target.Label, Domain: *r.Target.Domain}
		if err := validateTarget(target); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if key != target.Key() {
			return nil, fmt.Errorf("key %q does not match target %q", key, target.Key())
		}
		records[key] = Record{Target: target, PlistPath: *r.PlistPath, WasEnabled: *r.WasEnabled, WasRunning: *r.WasRunning, SavedAt: r.SavedAt}
	}
	return records, nil
}
