package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/launchd"
)

func (a *App) renderList(height int) string {
	width, _ := a.panelWidths()
	rowWidth := width - 2
	if rowWidth < 20 {
		rowWidth = width
	}
	var lines []string
	lines = append(lines, lipgloss.NewStyle().Bold(true).Render(fitText("Services", rowWidth)))
	for i, s := range a.services {
		if !s.Registered && !a.showUnregistered {
			continue
		}
		st := a.statuses[s.Label]
		running := st != nil && st.State == launchd.StateRunning
		crashed := st != nil && st.State == launchd.StateCrashed
		missing := s.Missing
		marker := dot(running, crashed, missing)

		pid := ""
		if st != nil && st.PID > 0 {
			pid = fmt.Sprintf("[%d]", st.PID)
		}
		enabled := ""
		if st != nil && !st.Enabled {
			enabled = "off"
		}
		isSystem := s.Target.WithDefaultLabel(s.Label).Domain == launchd.DomainSystem
		domain := ""
		if isSystem {
			domain = "sys"
		}
		row := serviceRow(marker, s.Display, enabled, domain, pid, rowWidth, isSystem)
		// Faint unregistered rows so the eye treats registered as primary.
		if !s.Registered {
			row = lipgloss.NewStyle().Faint(true).Render(row)
		}
		if i == a.selected {
			row = styleSelected.Render(row)
		}
		lines = append(lines, row)
		if i == a.selected && s.Description != "" {
			for _, line := range wrapListHint(s.Description, rowWidth-2, 2) {
				lines = append(lines, styleListHint.Render("  "+line))
			}
		}
	}
	lines = fitPanelLines(lines, fixedPanelContentHeight(styleListBox, height))
	return fixedPanelStyle(styleListBox, height).Width(width).Render(strings.Join(lines, "\n"))
}

func wrapListHint(s string, width, maxLines int) []string {
	if width <= 0 || maxLines <= 0 {
		return nil
	}
	wrapped := wrapIndented(s, width, "")
	lines := strings.Split(wrapped, "\n")
	if len(lines) <= maxLines {
		return lines
	}
	lines = lines[:maxLines]
	lines[maxLines-1] = truncate(lines[maxLines-1], width)
	return lines
}

func serviceRow(marker, display, enabled, domain, pid string, width int, system bool) string {
	var rightParts []string
	if enabled != "" {
		rightParts = append(rightParts, enabled)
	}
	if domain != "" {
		rightParts = append(rightParts, domain)
	}
	if pid != "" {
		rightParts = append(rightParts, pid)
	}
	right := strings.Join(rightParts, " ")
	if right == "" {
		return fitText(marker+" "+display, width)
	}
	nameWidth := width - lipgloss.Width(marker) - 2 - lipgloss.Width(right)
	if nameWidth < 6 {
		nameWidth = 6
	}
	name := fitText(display, nameWidth)
	if system {
		name = styleSystemName.Render(name)
		right = renderSystemRight(right)
	}
	row := fmt.Sprintf("%s %s %s", marker, name, right)
	padding := width - lipgloss.Width(row)
	if padding > 0 {
		row += strings.Repeat(" ", padding)
	}
	return row
}

func renderSystemRight(right string) string {
	parts := strings.Split(right, " ")
	for i, part := range parts {
		if part == "sys" {
			parts[i] = styleSystemTag.Render("sys")
		}
	}
	return strings.Join(parts, " ")
}

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	limit := n - 1
	width := 0
	var b strings.Builder
	for _, r := range s {
		part := string(r)
		partWidth := lipgloss.Width(part)
		if width+partWidth > limit {
			break
		}
		b.WriteRune(r)
		width += partWidth
	}
	return b.String() + "…"
}
