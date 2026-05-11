package ui

import (
	"fmt"
	"strings"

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

	return styleDetailBox.Width(60).Render(b.String())
}

// renderStatusBar renders the bottom key hints.
func (a *App) renderStatusBar() string {
	keys := "[S]tart  [s]top  [r]estart  [l]ogs  [e]dit  [E]ditCfg  [t]est  [p]orts  [?]help  [q]uit"
	return styleStatusBar.Render(keys)
}
