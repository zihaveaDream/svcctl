package main

import (
	"fmt"
	"os"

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

	cfg := config.Defaults()

	// Only seed services from the user-home LaunchAgents dir (ScanDirs[0]);
	// /Library/LaunchAgents is usually too noisy for an initial config.
	if len(cfg.ScanDirs) > 0 {
		plists, err := discover.Scan(cfg.ScanDirs[0])
		if err != nil && !os.IsNotExist(err) {
			return err
		}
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
	}

	if err := config.Write(cfgPath, cfg); err != nil {
		return err
	}
	fmt.Printf("wrote %s with %d services\n", cfgPath, len(cfg.Services))
	return nil
}
