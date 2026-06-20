package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
)

func runSelftest() error {
	cfgPath, _ := config.DefaultPath()
	cfg, err := config.Read(cfgPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read config: %w", err)
	}
	if cfg == nil {
		cfg = config.Defaults()
	}

	plists, err := discover.ScanAll(cfg.ScanDirs)
	if err != nil {
		return err
	}
	svcs := discover.Merge(plists, cfg)
	c := launchd.New()

	fmt.Printf("config:  %s\n", cfgPath)
	fmt.Printf("scanned: %d plist(s); merged: %d service(s)\n\n", len(plists), len(svcs))

	for _, s := range svcs {
		fmt.Printf("== %s (%s) ==\n", s.Display, s.Label)
		fmt.Printf("  desc:   %s\n", s.Description)
		fmt.Printf("  domain: %s\n", s.Target.WithDefaultLabel(s.Label).Domain)
		fmt.Printf("  plist:  %s\n", s.PlistPath)
		fmt.Printf("  config: %s\n", s.ConfigPath)
		target := s.Target.WithDefaultLabel(s.Label)
		st, err := c.Status(target)
		if err != nil {
			fmt.Printf("  status: ERR %v\n", err)
		} else {
			enabled, _ := c.IsEnabled(target)
			fmt.Printf("  status: %s enabled=%t pid=%d exit=%d\n", st.State, enabled, st.PID, st.LastExitCode)
			if st.PID > 0 {
				ports, err := probe.Ports(st.PID)
				if err != nil {
					fmt.Printf("  ports:  ERR %v\n", err)
				} else {
					fmt.Printf("  ports:  %v\n", ports)
				}
				m, err := probe.Metrics(st.PID)
				if err != nil {
					fmt.Printf("  proc:   ERR %v\n", err)
				} else {
					fmt.Printf("  proc:   cpu=%.1f%% rss=%d etime=%s\n", m.CPUPercent, m.RSSBytes, m.Etime)
				}
			}
		}
		if s.Proxy != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			r := probe.Curl(ctx, s.Proxy, probe.DefaultCurlURL, 5*time.Second)
			cancel()
			if r.Err != "" {
				fmt.Printf("  curl:   ERR %s\n", r.Err)
			} else {
				fmt.Printf("  curl:   HTTP %d (%s)\n", r.HTTPCode, r.Duration.Round(time.Millisecond))
			}
		}
		fmt.Println()
	}
	return nil
}
