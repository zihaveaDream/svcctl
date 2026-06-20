package restore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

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
	records, err := s.load()
	if err != nil {
		return err
	}
	record.SavedAt = time.Now()
	records[record.Target.Key()] = record
	return s.save(records)
}

func (s *Store) Get(target launchd.Target) (Record, bool, error) {
	records, err := s.load()
	if err != nil {
		return Record{}, false, err
	}
	record, ok := records[target.Key()]
	return record, ok, nil
}

func (s *Store) Delete(target launchd.Target) error {
	records, err := s.load()
	if err != nil {
		return err
	}
	delete(records, target.Key())
	return s.save(records)
}

func (s *Store) load() (map[string]Record, error) {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]Record{}, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return map[string]Record{}, nil
	}
	var records map[string]Record
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, err
	}
	if records == nil {
		records = map[string]Record{}
	}
	return records, nil
}

func (s *Store) save(records map[string]Record) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(s.Path, data, 0o600)
}
