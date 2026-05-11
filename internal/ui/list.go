package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/launchd"
)

func (a *App) renderList() string {
	const width = 28
	var lines []string
	lines = append(lines, lipgloss.NewStyle().Bold(true).Render("Services"))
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
		row := fmt.Sprintf("%s %-12s %s", marker, truncate(s.Display, 12), pid)
		// Faint unregistered rows so the eye treats registered as primary.
		if !s.Registered {
			row = lipgloss.NewStyle().Faint(true).Render(row)
		}
		if i == a.selected {
			row = styleSelected.Render(row)
		}
		lines = append(lines, row)
	}
	return styleListBox.Width(width).Render(strings.Join(lines, "\n"))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
