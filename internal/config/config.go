package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
	ScannedPlists    int      // Number of files examined, including parse failures.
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
	meta, err := toml.DecodeFile(path, &raw)
	if err != nil {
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

	// Older writers encoded an omitted refresh_interval as an empty string.
	if raw.RefreshInterval != "" {
		d, err := time.ParseDuration(raw.RefreshInterval)
		if err != nil {
			return nil, fmt.Errorf("refresh_interval: %w", err)
		}
		if d <= 0 {
			return nil, fmt.Errorf("refresh_interval: expected positive duration, got %q", raw.RefreshInterval)
		}
		if d < time.Second {
			cfg.Warnings = append(cfg.Warnings, fmt.Sprintf("refresh_interval=%s: polling more than once per second may increase CPU use", d))
		}
		cfg.RefreshInterval = d
	}
	if err := validateServices(cfg.Services); err != nil {
		return nil, err
	}
	for _, key := range meta.Undecoded() {
		cfg.Warnings = append(cfg.Warnings, "unknown configuration key: "+key.String())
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
	data, err := Encode(cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o666)
}

// Encode produces the same configuration as Write without touching the file system.
// Zero values for omitted fields retain the existing write-time defaults.
func Encode(cfg *Config) ([]byte, error) {
	if err := validateLanguage(cfg.Language); err != nil {
		return nil, err
	}
	if err := validateServices(cfg.Services); err != nil {
		return nil, err
	}
	if cfg.RefreshInterval < 0 {
		return nil, fmt.Errorf("refresh_interval: negative duration %s", cfg.RefreshInterval)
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
	var data bytes.Buffer
	if err := toml.NewEncoder(&data).Encode(raw); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func validateServices(services []Service) error {
	seen := make(map[string]int, len(services))
	for i, svc := range services {
		if strings.TrimSpace(svc.Label) == "" {
			return fmt.Errorf("[[service]] #%d label: missing or empty", i+1)
		}
		if prev, ok := seen[svc.Label]; ok {
			return fmt.Errorf("[[service]] #%d label: %q duplicates #%d", i+1, svc.Label, prev)
		}
		seen[svc.Label] = i + 1
		for j, port := range svc.Ports {
			if port < 1 || port > 65535 {
				return fmt.Errorf("[[service]] #%d ports[%d]: %d outside 1–65535", i+1, j, port)
			}
		}
	}
	return nil
}

func validateLanguage(language string) error {
	switch language {
	case "", "zh", "en":
		return nil
	default:
		return fmt.Errorf("language: unsupported value %q (use zh or en)", language)
	}
}
