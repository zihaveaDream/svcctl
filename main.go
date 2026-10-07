package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/buildinfo"
	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/ui"
)

const usage = `svcctl - TUI manager for launchd user/global LaunchAgents

Usage:
  svcctl              start the TUI
  svcctl --init       generate ~/.config/svcctl/config.toml from current LaunchAgents
  svcctl --selftest   print discover + status + lsof diagnostic snapshot
  svcctl --power      print pmset power/sleep assertion diagnosis
  svcctl --version    show version
  svcctl --help       show this help`

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v":
			fmt.Println(buildinfo.String())
			return
		case "--init":
			if err := runInit(); err != nil {
				fmt.Fprintln(os.Stderr, "svcctl --init:", err)
				os.Exit(1)
			}
			return
		case "--selftest":
			if err := runSelftest(); err != nil {
				fmt.Fprintln(os.Stderr, "svcctl --selftest:", err)
				os.Exit(1)
			}
			return
		case "--power":
			if err := runPower(); err != nil {
				fmt.Fprintln(os.Stderr, "svcctl --power:", err)
				os.Exit(1)
			}
			return
		case "--help", "-h":
			fmt.Println(usage)
			return
		}
	}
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
		cfg = config.Defaults()
	}

	plists, err := discover.ScanAll(cfg.ScanDirs)
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	services := discover.Merge(plists, cfg)

	app := ui.NewApp(cfg, cfgPath, launchd.New(), services)
	p := tea.NewProgram(app, tea.WithAltScreen())
	_, err = p.Run()
	return err
}
