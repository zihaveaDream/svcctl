package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/launchd"
)

func (a *App) renderDetail() string {
	if len(a.services) == 0 {
		return styleDetailBox.Render("(no service)")
	}
	s := a.services[a.selected]
	st := a.statuses[s.Label]

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", lipgloss.NewStyle().Bold(true).Render(s.Display))
	fmt.Fprintf(&b, "Label:       %s\n", s.Label)
	if st != nil {
		fmt.Fprintf(&b, "State:       %s\n", st.State)
		if st.PID > 0 {
			fmt.Fprintf(&b, "PID:         %d\n", st.PID)
		}
		if st.LastExitCode != 0 {
			fmt.Fprintf(&b, "LastExit:    %d\n", st.LastExitCode)
		}
	} else {
		fmt.Fprintf(&b, "State:       %s\n", launchd.StateUnknown)
	}
	if len(s.Ports) > 0 {
		fmt.Fprintf(&b, "Cfg Ports:   %v\n", s.Ports)
	}
	if ports, ok := a.portsByLabel[s.Label]; ok {
		fmt.Fprintf(&b, "Live Ports:  %v\n", ports)
	}
	if r, ok := a.lastCurl[s.Label]; ok {
		if r.Err != "" {
			fmt.Fprintf(&b, "Curl:        ERR %s\n", r.Err)
		} else {
			fmt.Fprintf(&b, "Curl:        HTTP %d  %s\n", r.HTTPCode, r.Duration.Round(time.Millisecond))
		}
	}
	if s.ConfigPath != "" {
		fmt.Fprintf(&b, "ConfigPath:  %s\n", s.ConfigPath)
	}
	if s.StdoutLog != "" {
		fmt.Fprintf(&b, "StdoutLog:   %s\n", s.StdoutLog)
	}
	if s.StderrLog != "" {
		fmt.Fprintf(&b, "StderrLog:   %s\n", s.StderrLog)
	}
	if s.PlistPath != "" {
		fmt.Fprintf(&b, "Plist:       %s\n", s.PlistPath)
	}
	if pm, ok := a.metricsByLabel[s.Label]; ok && pm != nil && pm.Etime != "" {
		fmt.Fprintf(&b, "Uptime:      %s\n", pm.Etime)
		fmt.Fprintf(&b, "CPU:         %.1f%%\n", pm.CPUPercent)
		fmt.Fprintf(&b, "RSS:         %s\n", humanBytes(pm.RSSBytes))
	}
	if preview, ok := a.previewByLabel[s.Label]; ok && len(preview) > 0 {
		fmt.Fprintf(&b, "\nRecent log:\n")
		for _, line := range preview {
			fmt.Fprintf(&b, "  %s\n", truncate(line, 56))
		}
	}

	return styleDetailBox.Width(60).Render(b.String())
}

func humanBytes(n int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	switch {
	case n >= GB:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(GB))
	case n >= MB:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(MB))
	case n >= KB:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(KB))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// renderStatusBar renders the bottom key hints.
func (a *App) renderStatusBar() string {
	keys := "[S]tart  [s]top  [r]estart  [l]ogs  [e]dit  [E]ditCfg  [t]est  [p]orts  [H]toggleUnreg  [?]help  [q]uit"
	return styleStatusBar.Render(keys)
}
