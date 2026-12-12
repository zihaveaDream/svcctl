package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/buildinfo"
	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/ui"
)

const usage = `svcctl - TUI manager for user/global LaunchAgents and system LaunchDaemons

Usage:
  svcctl                       start the TUI
  svcctl --init                create ~/.config/svcctl/config.toml from ~/Library/LaunchAgents
  svcctl --selftest            report status, ports and processes, and request Google
                               through each registered proxy
  svcctl --selftest --offline  run local checks and skip all proxy requests
  svcctl --power               show sleep diagnostics and raw pmset output
  svcctl --version, -v         show version
  svcctl --help, -h            show this help

Exit codes: 0 success, 1 command error, 2 invalid arguments`

type command struct {
	name    string
	offline bool
}

func parseCommand(args []string) (command, error) {
	switch len(args) {
	case 0:
		return command{}, nil
	case 1:
		switch args[0] {
		case "-h", "--help":
			return command{name: "--help"}, nil
		case "-v", "--version":
			return command{name: "--version"}, nil
		case "--init", "--selftest", "--power":
			return command{name: args[0]}, nil
		}
	case 2:
		if args[0] == "--selftest" && args[1] == "--offline" {
			return command{name: "--selftest", offline: true}, nil
		}
	}
	return command{}, fmt.Errorf("invalid arguments: %q", args)
}

func main() {
	os.Exit(executeCLI(os.Args[1:], os.Stdout, os.Stderr, func(c command) error {
		switch c.name {
		case "--init":
			return runInit(os.Stdout, os.Stderr)
		case "--selftest":
			return runSelftest(os.Stdout, c.offline)
		case "--power":
			return runPower()
		default:
			return run()
		}
	}))
}

func executeCLI(args []string, stdout, stderr io.Writer, handle func(command) error) int {
	c, err := parseCommand(args)
	if err != nil {
		fmt.Fprintln(stderr, "svcctl:", err)
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch c.name {
	case "--version":
		fmt.Fprintln(stdout, buildinfo.String())
	case "--help":
		fmt.Fprintln(stdout, usage)
	default:
		if err := handle(c); err != nil {
			prefix := "svcctl"
			if c.name != "" {
				prefix += " " + c.name
			}
			fmt.Fprintf(stderr, "%s: %v\n", prefix, err)
			return 1
		}
	}
	return 0
}

// Only initial startup and self-test may use defaults for a missing file.
func loadServices(path string) (*config.Config, []*discover.Service, error) {
	cfg, services, err := discover.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg = config.Defaults()
		services, err = discover.ScanConfig(cfg)
	}
	return cfg, services, err
}

func run() error {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, services, err := loadServices(cfgPath)
	if err != nil {
		return err
	}

	app := ui.NewApp(cfg, cfgPath, launchd.New(), services)
	defer app.Close()
	p := tea.NewProgram(app, tea.WithAltScreen())
	_, err = p.Run()
	return err
}
