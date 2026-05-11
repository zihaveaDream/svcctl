package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	defaultRefreshInterval = 2 * time.Second
	defaultLogPreviewLines = 5
)

type Service struct {
	Label      string `toml:"label"`
	Display    string `toml:"display"`
	Ports      []int  `toml:"ports"`
	Proxy      string `toml:"proxy"`
	ConfigPath string `toml:"config_path"`
}

type Config struct {
	RefreshInterval time.Duration
	LogPreviewLines int
	Services        []Service
}

type rawConfig struct {
	RefreshInterval string    `toml:"refresh_interval"`
	LogPreviewLines int       `toml:"log_preview_lines"`
	Services        []Service `toml:"service"`
}

func Read(path string) (*Config, error) {
	var raw rawConfig
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return nil, err
	}

	cfg := &Config{
		RefreshInterval: defaultRefreshInterval,
		LogPreviewLines: defaultLogPreviewLines,
		Services:        raw.Services,
	}

	if raw.RefreshInterval != "" {
		d, err := time.ParseDuration(raw.RefreshInterval)
		if err != nil {
			return nil, fmt.Errorf("refresh_interval: %w", err)
		}
		cfg.RefreshInterval = d
	}
	if raw.LogPreviewLines > 0 {
		cfg.LogPreviewLines = raw.LogPreviewLines
	}
	return cfg, nil
}

func isNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, os.ErrNotExist)
}

// DefaultPath returns ~/.config/svcctl/config.toml using $HOME.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "svcctl", "config.toml"), nil
}

// Write serializes cfg to path, creating parent dirs as needed.
func Write(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw := rawConfig{
		LogPreviewLines: cfg.LogPreviewLines,
		Services:        cfg.Services,
	}
	if cfg.RefreshInterval > 0 {
		raw.RefreshInterval = cfg.RefreshInterval.String()
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := toml.NewEncoder(f)
	return enc.Encode(raw)
}
