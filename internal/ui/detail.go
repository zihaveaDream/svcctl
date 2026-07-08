package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/launchd"
)

func (a *App) renderDetail(height int) string {
	_, detailWidth := a.panelWidths()
	if len(a.services) == 0 {
		return fixedPanelStyle(styleDetailBox, height).Width(detailWidth).Render("(no service)")
	}
	s := a.services[a.selected]
	st := a.statuses[s.Label]
	textWidth := detailTextWidth(detailWidth)
	valueWidth := detailValueWidth(detailWidth)

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", lipgloss.NewStyle().Bold(true).Render(truncate(s.Display, textWidth)))
	fmt.Fprintf(&b, "Mode:        %s\n", styleModeInline.Render(a.keyModeLabel()))
	fmt.Fprintf(&b, "Mode keys:   %s\n", wrapIndented(a.modeGuideText(), valueWidth, "             "))
	if s.Description != "" {
		fmt.Fprintf(&b, "About:       %s\n", wrapIndented(s.Description, valueWidth, "             "))
	}
	fmt.Fprintf(&b, "Label:       %s\n", truncate(s.Label, valueWidth))
	fmt.Fprintf(&b, "Domain:      %s\n", truncate(fmt.Sprint(s.Target.WithDefaultLabel(s.Label).Domain), valueWidth))
	if st != nil {
		fmt.Fprintf(&b, "State:       %s\n", truncate(fmt.Sprint(st.State), valueWidth))
		fmt.Fprintf(&b, "Enabled:     %s\n", truncate(fmt.Sprint(st.Enabled), valueWidth))
		if st.PID > 0 {
			fmt.Fprintf(&b, "PID:         %d\n", st.PID)
		}
		if st.LastExitCode != 0 {
			fmt.Fprintf(&b, "LastExit:    %d\n", st.LastExitCode)
		}
	} else {
		fmt.Fprintf(&b, "State:       %s\n", truncate(fmt.Sprint(launchd.StateUnknown), valueWidth))
	}
	if len(s.Ports) > 0 {
		fmt.Fprintf(&b, "Cfg Ports:   %s\n", truncate(fmt.Sprint(s.Ports), valueWidth))
	}
	if ports, ok := a.portsByLabel[s.Label]; ok {
		fmt.Fprintf(&b, "Live Ports:  %s\n", truncate(fmt.Sprint(ports), valueWidth))
	}
	if r, ok := a.lastCurl[s.Label]; ok {
		if r.Err != "" {
			fmt.Fprintf(&b, "Curl:        %s\n", truncate("ERR "+r.Err, valueWidth))
		} else {
			fmt.Fprintf(&b, "Curl:        %s\n", truncate(fmt.Sprintf("HTTP %d  %s", r.HTTPCode, r.Duration.Round(time.Millisecond)), valueWidth))
		}
	}
	if s.ConfigPath != "" {
		fmt.Fprintf(&b, "ConfigPath:  %s\n", truncate(s.ConfigPath, valueWidth))
	}
	if s.StdoutLog != "" {
		fmt.Fprintf(&b, "StdoutLog:   %s\n", truncate(s.StdoutLog, valueWidth))
	}
	if s.StderrLog != "" {
		fmt.Fprintf(&b, "StderrLog:   %s\n", truncate(s.StderrLog, valueWidth))
	}
	if s.PlistPath != "" {
		fmt.Fprintf(&b, "Plist:       %s\n", truncate(s.PlistPath, valueWidth))
	}
	if pm, ok := a.metricsByLabel[s.Label]; ok && pm != nil && pm.Etime != "" {
		fmt.Fprintf(&b, "Uptime:      %s\n", truncate(pm.Etime, valueWidth))
		fmt.Fprintf(&b, "CPU:         %s\n", truncate(fmt.Sprintf("%.1f%%", pm.CPUPercent), valueWidth))
		fmt.Fprintf(&b, "RSS:         %s\n", truncate(humanBytes(pm.RSSBytes), valueWidth))
	}
	if preview, ok := a.previewByLabel[s.Label]; ok && len(preview) > 0 {
		fmt.Fprintf(&b, "\nRecent log:\n")
		for _, line := range preview {
			fmt.Fprintf(&b, "  %s\n", truncate(line, textWidth-2))
		}
	}

	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	lines = fitPanelLines(lines, fixedPanelContentHeight(styleDetailBox, height))
	return fixedPanelStyle(styleDetailBox, height).Width(detailWidth).Render(strings.Join(lines, "\n"))
}

func detailTextWidth(panelWidth int) int {
	width := panelWidth - styleDetailBox.GetHorizontalPadding()
	if width < 1 {
		return panelWidth
	}
	return width
}

func detailValueWidth(panelWidth int) int {
	const labelWidth = 13
	width := detailTextWidth(panelWidth) - labelWidth
	if width < 8 {
		return 8
	}
	return width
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
func (a *App) renderStatusBar(width int) string {
	badge := styleModeBadge.Render(a.keyModeLabel())
	sort := styleModeText.Render("sort:" + a.sortLabel())
	prefix := badge + " " + sort
	hintWidth := width - lipgloss.Width(prefix) - 4
	hints := ""
	if width <= 0 {
		hints = renderKeyHints(a.modeKeyHints(), 0)
	} else if hintWidth > 0 {
		hints = renderKeyHints(a.modeKeyHints(), hintWidth)
	}
	text := prefix
	if hints != "" {
		text += "  " + hints
	}
	return styleStatusBar.Render(text)
}

type keyHint struct {
	Key    string
	Action string
}

func renderKeyHints(keys []keyHint, width int) string {
	var parts []string
	used := 0
	for _, key := range keys {
		rendered := styleKeyCap.Render(key.Key) + styleKeyText.Render(key.Action)
		renderedWidth := lipgloss.Width(rendered)
		separator := ""
		if len(parts) > 0 {
			separator = "  "
		}
		nextWidth := used + lipgloss.Width(separator) + renderedWidth
		if width > 0 && nextWidth > width {
			break
		}
		parts = append(parts, separator+rendered)
		used = nextWidth
	}
	return strings.Join(parts, "")
}
