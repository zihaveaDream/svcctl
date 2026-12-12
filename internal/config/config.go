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
	defaultLanguage        = "zh"
	defaultRefreshInterval = 2 * time.Second
	defaultLogPreviewLines = 5
)

var defaultExcludePrefixes = []string{
	"com.apple.",
	"com.google.",
	"com.adobe.",
	"com.microsoft.",
	"com.oracle.",
	"com.docker.",
	"homebrew.mxcl.",
}

type Service struct {
	Label       string `toml:"label"`
	Display     string `toml:"display"`
	Description string `toml:"description"`
	Ports       []int  `toml:"ports"`
	Proxy       string `toml:"proxy"`
	ConfigPath  string `toml:"config_path"`
}

type Config struct {
	Language         string
	RefreshInterval  time.Duration
	LogPreviewLines  int
	ScanDirs         []string
	ExcludePrefixes  []string
	ShowUnregistered bool
	Services         []Service
	Warnings         []string // Read-time diagnostics, never persisted.
}

type rawConfig struct {
	Language         string    `toml:"language"`
	RefreshInterval  string    `toml:"refresh_interval"`
	LogPreviewLines  int       `toml:"log_preview_lines"`
	ScanDirs         []string  `toml:"scan_dirs"`
	ExcludePrefixes  []string  `toml:"exclude_prefixes"`
	ShowUnregistered *bool     `toml:"show_unregistered"`
	Services         []Service `toml:"service"`
}

func Read(path string) (*Config, error) {
	var raw rawConfig
	if _, err := toml.DecodeFile(path, &raw); err != nil {
		return nil, err
	}

	cfg := &Config{
		Language:         raw.Language,
		RefreshInterval:  defaultRefreshInterval,
		LogPreviewLines:  defaultLogPreviewLines,
		ScanDirs:         raw.ScanDirs,
		ExcludePrefixes:  raw.ExcludePrefixes,
		ShowUnregistered: true,
		Services:         raw.Services,
	}
	if err := validateLanguage(cfg.Language); err != nil {
		return nil, err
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
	if raw.ShowUnregistered != nil {
		cfg.ShowUnregistered = *raw.ShowUnregistered
	}
	applyDefaults(cfg)
	return cfg, nil
}

// Defaults returns a Config populated with the same defaults Read applies
// when fields are absent. Useful when no config file exists yet.
func Defaults() *Config {
	cfg := &Config{
		RefreshInterval:  defaultRefreshInterval,
		LogPreviewLines:  defaultLogPreviewLines,
		ShowUnregistered: true,
	}
	applyDefaults(cfg)
	return cfg
}

// applyDefaults populates zero-valued language/scan/exclude fields with defaults.
func applyDefaults(cfg *Config) {
	if cfg.Language == "" {
		cfg.Language = defaultLanguage
	}
	if len(cfg.ScanDirs) == 0 {
		if home, err := os.UserHomeDir(); err == nil {
			cfg.ScanDirs = []string{
				filepath.Join(home, "Library", "LaunchAgents"),
				"/Library/LaunchAgents",
				"/Library/LaunchDaemons",
			}
		} else {
			cfg.ScanDirs = []string{"/Library/LaunchAgents", "/Library/LaunchDaemons"}
		}
	}
	if len(cfg.ExcludePrefixes) == 0 {
		cfg.ExcludePrefixes = append([]string(nil), defaultExcludePrefixes...)
	}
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
	if err := validateLanguage(cfg.Language); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	showUnreg := cfg.ShowUnregistered
	raw := rawConfig{
		Language:         cfg.Language,
		LogPreviewLines:  cfg.LogPreviewLines,
		ScanDirs:         cfg.ScanDirs,
		ExcludePrefixes:  cfg.ExcludePrefixes,
		ShowUnregistered: &showUnreg,
		Services:         cfg.Services,
	}
	if raw.Language == "" {
		raw.Language = defaultLanguage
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

func validateLanguage(language string) error {
	switch language {
	case "", "zh", "en":
		return nil
	default:
		return fmt.Errorf("language: unsupported value %q (use zh or en)", language)
	}
}
