package ui

import "github.com/charmbracelet/lipgloss"

var (
	colorRunning = lipgloss.Color("42")  // green
	colorStopped = lipgloss.Color("244") // grey
	colorCrashed = lipgloss.Color("196") // red
	colorMissing = lipgloss.Color("214") // yellow
	colorBorder  = lipgloss.Color("240")
	colorAccent  = lipgloss.Color("33")

	styleApp = lipgloss.NewStyle().Padding(0, 1)

	styleListBox = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	styleDetailBox = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	styleSelected = lipgloss.NewStyle().
			Foreground(lipgloss.Color("0")).
			Background(colorAccent).
			Bold(true)

	styleStatusBar = lipgloss.NewStyle().
			Foreground(lipgloss.Color("250")).
			Background(lipgloss.Color("236")).
			Padding(0, 1)

	styleToastErr = lipgloss.NewStyle().
			Foreground(lipgloss.Color("255")).
			Background(lipgloss.Color("124")).
			Padding(0, 1).
			Bold(true)

	styleToastOK = lipgloss.NewStyle().
			Foreground(lipgloss.Color("0")).
			Background(colorRunning).
			Padding(0, 1).
			Bold(true)
)

// dot returns the state indicator glyph + color.
func dot(running, crashed, missing bool) string {
	switch {
	case missing:
		return lipgloss.NewStyle().Foreground(colorMissing).Render("⚠")
	case crashed:
		return lipgloss.NewStyle().Foreground(colorCrashed).Render("✗")
	case running:
		return lipgloss.NewStyle().Foreground(colorRunning).Render("●")
	default:
		return lipgloss.NewStyle().Foreground(colorStopped).Render("○")
	}
}
