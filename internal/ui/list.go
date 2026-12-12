package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"svcctl/internal/buildinfo"
	"svcctl/internal/launchd"
)

func (a *App) renderList(height int) string {
	width, _ := a.panelWidths()
	rowWidth := max(1, width-styleListBox.GetHorizontalPadding())
	capacity := fixedPanelContentHeight(styleListBox, height)
	if capacity == 0 {
		capacity = 16 // Default content area until Bubble Tea sends the window size.
	}
	var lines []string
	if capacity > 1 || len(a.visible) == 0 {
		title := lipgloss.NewStyle().Bold(true).Render("svcctl") + " " + styleVersion.Render(buildinfo.Short())
		if len(a.cfg.Warnings) > 0 {
			title += fmt.Sprintf("  ! %d · ?", len(a.cfg.Warnings))
		}
		lines = append(lines, fitText(title, rowWidth))
	}
	if s := a.current(); s != nil && len(a.visible) > 0 {
		// The visible indices are sorted by the current service order. Avoid a
		// second pass over filtered-out services on every redraw.
		pos := sort.SearchInts(a.visible, a.selected)
		remaining := capacity - len(lines)
		hints := wrapListHint(cleanProxyText(s.DescriptionFor(a.cfg.Language)), rowWidth-2, min(2, remaining-1))
		rows := min(len(a.visible), remaining-len(hints))
		start := min(max(0, pos-rows/2), len(a.visible)-rows)
		for _, i := range a.visible[start : start+rows] {
			s := a.services[i]
			st := a.statuses[serviceKey(s)]
			running := st != nil && st.State == launchd.StateRunning
			crashed := st != nil && st.State == launchd.StateCrashed
			missing := s.Missing || s.LoadError != ""
			marker := dot(running, crashed, missing)

			pid := ""
			if st != nil && st.PID > 0 {
				pid = fmt.Sprintf("[%d]", st.PID)
			}
			enabled := ""
			if st != nil && !st.EnabledKnown && !missing {
				enabled = "?"
			} else if st != nil && !st.Enabled && !missing {
				enabled = "off"
			}
			if a.serviceOperation != nil && a.serviceOperation.key == serviceKey(s) {
				enabled = strings.TrimSpace("… " + enabled)
			}
			isSystem := s.Target.WithDefaultLabel(s.Label).Domain == launchd.DomainSystem
			domain := ""
			if isSystem {
				domain = "sys"
			} else if _, sameLabel := a.targets[launchd.SystemTarget(s.Label).Key()]; sameLabel || s.Ambiguous {
				domain = "user"
			}
			row := serviceRow(marker, cleanProxyText(s.Display), enabled, domain, pid, rowWidth, isSystem)
			// Faint unregistered rows so the eye treats registered as primary.
			if !s.Registered {
				row = lipgloss.NewStyle().Faint(true).Render(row)
			}
			if i == a.selected {
				row = styleSelected.Render(row)
			}
			lines = append(lines, row)
			if i == a.selected {
				for _, line := range hints {
					lines = append(lines, styleListHint.Render("  "+line))
				}
			}
		}
	} else if len(lines) < capacity {
		lines = append(lines, truncate(a.emptyReason(), rowWidth))
	}
	return fixedPanelStyle(styleListBox, height).Width(width).Render(strings.Join(lines, "\n"))
}

func wrapListHint(s string, width, maxLines int) []string {
	if width <= 0 || maxLines <= 0 || s == "" {
		return nil
	}
	wrapped := ansi.Hardwrap(truncate(s, width*maxLines), width, true)
	lines := strings.Split(wrapped, "\n")
	if len(lines) <= maxLines {
		return lines
	}
	lines = lines[:maxLines]
	lines[maxLines-1] = truncate(lines[maxLines-1], width-1) + "…"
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
	nameWidth = max(1, nameWidth)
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
	return truncate(row, width)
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
	return ansi.Truncate(s, n, "…")
}
