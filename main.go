package main

import (
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/ui"
)

const labelPrefix = "com.r3d."

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "svcctl:", err)
		os.Exit(1)
	}
}

func run() error {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return err
	}

	cfg, err := config.Read(cfgPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read config: %w", err)
	}
	if cfg == nil {
		cfg = &config.Config{}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	plists, err := discover.Scan(filepath.Join(home, "Library", "LaunchAgents"), labelPrefix)
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	services := discover.Merge(plists, cfg)

	app := ui.NewApp(cfg, cfgPath, launchd.New(), services)
	p := tea.NewProgram(app, tea.WithAltScreen())
	_, err = p.Run()
	return err
}
