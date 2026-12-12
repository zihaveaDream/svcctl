package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"svcctl/internal/config"
	"svcctl/internal/discover"
)

func runInit(out, warnings io.Writer) error {
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return err
	}

	cfg := config.Defaults()

	// Only seed services from the user-home LaunchAgents dir (ScanDirs[0]);
	// /Library/LaunchAgents is usually too noisy for an initial config.
	if len(cfg.ScanDirs) > 0 {
		plists, err := discover.Scan(cfg.ScanDirs[0])
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, diagnostic := range discover.Diagnostics(plists) {
			fmt.Fprintln(warnings, diagnostic)
		}
		// Seed all user agents, even labels normally hidden by exclude_prefixes.
		for _, s := range discover.Merge(plists, nil) {
			if !s.Operable() {
				if len(s.Sources) > 1 {
					fmt.Fprintln(warnings, s.LoadError)
				}
				continue
			}
			cfg.Services = append(cfg.Services, config.Service{Label: s.Label, ConfigPath: s.ConfigPath})
		}
	}
	data, err := config.Encode(cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0755); err != nil {
		return err
	}
	if err := createConfig(cfgPath, data, func(f *os.File, data []byte) error { return writeAndClose(f, data) }); err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %s with %d services\n", cfgPath, len(cfg.Services))
	return nil
}

func writeAndClose(file io.WriteCloser, data []byte) error {
	n, err := file.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	return errors.Join(err, file.Close())
}

// createConfig grants exactly one initializer the right to write this path.
// On failure, remove a partial file only while the pathname still refers to it.
func createConfig(path string, data []byte, write func(*os.File, []byte) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists: %w", path, err)
	}
	if err != nil {
		return err
	}
	owner, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	if err = write(f, data); err == nil {
		return nil
	}
	failure := fmt.Errorf("write %s: %w", path, err)
	current, statErr := os.Lstat(path)
	if errors.Is(statErr, os.ErrNotExist) {
		return failure
	}
	if statErr != nil {
		return errors.Join(failure, statErr)
	}
	if os.SameFile(owner, current) {
		return errors.Join(failure, os.Remove(path))
	}
	return failure
}
