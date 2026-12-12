package ui

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
)

// visible holds indices into services. Rebuild on filtering or sorting, never
// while painting a frame.
func (a *App) clampSelectionToVisible() {
	a.visible = a.visible[:0]
	for i := range a.services {
		if a.isVisible(i) {
			a.visible = append(a.visible, i)
		}
	}
	if len(a.visible) == 0 {
		a.selected = -1
		return
	}
	pos := sort.SearchInts(a.visible, a.selected)
	a.selected = a.visible[min(pos, len(a.visible)-1)]
}

func (a *App) isVisible(i int) bool {
	if i < 0 || i >= len(a.services) {
		return false
	}
	s := a.services[i]
	if !s.Registered && !a.showUnregistered {
		return false
	}
	if a.filter == "" {
		return true
	}
	st := a.statuses[serviceKey(s)]
	for _, part := range strings.Fields(strings.ToLower(a.filter)) {
		switch part {
		case "state:running":
			if st == nil || st.State != launchd.StateRunning {
				return false
			}
		case "state:error":
			if !s.Missing && s.LoadError == "" && (st == nil || (st.State != launchd.StateCrashed && st.State != launchd.StateInvalid && st.StatusErr == nil && st.EnabledErr == nil)) {
				return false
			}
		case "state:disabled":
			if st == nil || !st.EnabledKnown || st.Enabled {
				return false
			}
		case "domain:user", "domain:system":
			if part != "domain:"+s.Target.Domain.String() {
				return false
			}
		default:
			if !strings.Contains(strings.ToLower(s.Label), part) && !strings.Contains(strings.ToLower(s.Display), part) {
				return false
			}
		}
	}
	return true
}

func (a *App) current() *discover.Service {
	if !a.isVisible(a.selected) {
		return nil
	}
	return a.services[a.selected]
}

func (a *App) selectKey(key string) {
	if key != "" {
		for i, s := range a.services {
			if serviceKey(s) == key {
				a.selected = i
				break
			}
		}
	}
	a.clampSelectionToVisible()
}

func (a *App) searchKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEsc:
		a.filter = a.previousFilter
		a.searching = false
	case tea.KeyEnter:
		a.searching = false
	case tea.KeyBackspace, tea.KeyCtrlH:
		runes := []rune(a.filter)
		if len(runes) > 0 {
			a.filter = string(runes[:len(runes)-1])
		}
	case tea.KeySpace:
		a.filter += " "
	case tea.KeyRunes:
		a.filter += cleanProxyText(string(msg.Runes))
	default:
		return nil
	}
	a.selectKey(a.previousSelection)
	return a.fetchMetricsAndPreview()
}

func (a *App) filterHint() string {
	if a.searching {
		return "/ " + a.filter + "  " + a.tr("Enter 应用  Esc 取消", "Enter apply  Esc cancel")
	}
	if a.filter != "" {
		return a.tr("筛选 ", "Filter ") + a.filter + "  " + a.tr("JUMP / Enter 清除", "JUMP / Enter clear")
	}
	return ""
}

func (a *App) pidFor(key string) int {
	if st := a.statuses[key]; st != nil {
		return st.PID
	}
	return 0
}
