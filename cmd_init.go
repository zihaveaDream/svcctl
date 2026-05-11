package main

import (
	"fmt"
	"os"
	"path/filepath"

	"svcctl/internal/config"
	"svcctl/internal/discover"
)

func runInit() error {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(cfgPath); err == nil {
		return fmt.Errorf("%s already exists; refusing to overwrite", cfgPath)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	plists, err := discover.Scan(filepath.Join(home, "Library", "LaunchAgents"), labelPrefix)
	if err != nil {
		return err
	}

	cfg := &config.Config{}
	for _, p := range plists {
		if p.Label == "" {
			continue
		}
		cfg.Services = append(cfg.Services, config.Service{
			Label:      p.Label,
			Display:    "", // user can fill
			ConfigPath: p.ConfigPath,
		})
	}
	if err := config.Write(cfgPath, cfg); err != nil {
		return err
	}
	fmt.Printf("wrote %s with %d services\n", cfgPath, len(cfg.Services))
	return nil
}
