package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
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
