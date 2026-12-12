package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
)

func runSelftest(out io.Writer, offline bool) error {
	path, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, services, err := loadServices(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "config:  %s\n", path)
	fmt.Fprintf(out, "scanned: %d plist(s); merged: %d service(s)\n", cfg.ScannedPlists, len(services))
	for _, warning := range cfg.Warnings {
		fmt.Fprintln(out, "warning:", warning)
	}
	if offline {
		fmt.Fprintln(out, "offline: skipping all proxy requests")
	}
	fmt.Fprintln(out)
	reportServices(context.Background(), out, launchd.New(), services, cfg.Language, offline)
	return nil
}

// Resolve launchd state once per batch. Bounded workers collect process and
// proxy diagnostics; one ordered writer keeps each service's errors together.
func reportServices(ctx context.Context, out io.Writer, controller launchd.Controller, services []*discover.Service, language string, offline bool) {
	targets := make([]launchd.Target, 0, len(services))
	for _, s := range services {
		if s.Operable() {
			targets = append(targets, s.Target.WithDefaultLabel(s.Label))
		}
	}
	states := launchd.Snapshot(launchd.WithContext(ctx, controller), targets)
	jobs := make(chan int, len(services))
	reports := make([]chan string, len(services))
	for i := range services {
		reports[i] = make(chan string, 1)
		jobs <- i
	}
	close(jobs)
	for range min(4, len(services)) {
		go func() {
			for i := range jobs {
				s := services[i]
				st := states[s.Target.WithDefaultLabel(s.Label).Key()]
				reports[i] <- describeService(ctx, s, st, language, offline)
			}
		}()
	}
	for _, report := range reports {
		fmt.Fprintln(out, <-report)
	}
}

func describeService(ctx context.Context, s *discover.Service, st *launchd.Status, language string, offline bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "== %s (%s) ==\n", s.Display, s.Label)
	fmt.Fprintf(&b, "  desc:   %s\n", s.DescriptionFor(language))
	fmt.Fprintf(&b, "  domain: %s\n", s.Target.Domain)
	fmt.Fprintf(&b, "  plist:  %s\n", s.PlistPath)
	fmt.Fprintf(&b, "  config: %s\n", s.ConfigPath)
	if !s.Operable() {
		reason := s.LoadError
		if reason == "" {
			reason = "missing plist"
		}
		fmt.Fprintln(&b, "  status: skipped:", reason)
		return b.String()
	}
	enabled := "unknown"
	if st.EnabledKnown && st.EnabledErr == nil {
		enabled = fmt.Sprint(st.Enabled)
	}
	fmt.Fprintf(&b, "  status: %s enabled=%s pid=%d exit=%d\n", st.State, enabled, st.PID, st.LastExitCode)
	if st.StatusErr != nil {
		fmt.Fprintln(&b, "  status: ERR", st.StatusErr)
	}
	if st.EnabledErr != nil {
		fmt.Fprintln(&b, "  enabled: ERR", st.EnabledErr)
	}
	if st.PID > 0 {
		portsCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		ports, err := probe.PortsContext(portsCtx, st.PID)
		cancel()
		if err != nil {
			fmt.Fprintln(&b, "  ports:  ERR", err)
		} else {
			fmt.Fprintln(&b, "  ports: ", ports)
		}
		m, err := probe.MetricsContext(ctx, st.PID)
		if err != nil {
			fmt.Fprintln(&b, "  proc:   ERR", err)
		} else {
			fmt.Fprintf(&b, "  proc:   cpu=%.1f%% rss=%d etime=%s\n", m.CPUPercent, m.RSSBytes, m.Etime)
		}
	}
	if s.Registered && s.Proxy != "" {
		if offline {
			fmt.Fprintln(&b, "  curl:   skipped (--offline)")
		} else {
			r := probe.Curl(ctx, s.Proxy, probe.DefaultCurlURL, 5*time.Second)
			if r.Err != "" {
				fmt.Fprintln(&b, "  curl:   ERR", r.Err)
			} else {
				fmt.Fprintf(&b, "  curl:   HTTP %d (%s)\n", r.HTTPCode, r.Duration.Round(time.Millisecond))
			}
		}
	}
	return b.String()
}
