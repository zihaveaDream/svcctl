package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/discover"
)

type KeyMode int

const (
	KeyModeNormal KeyMode = iota
	KeyModeJump
	KeyModeControl
)

type SortField int

const (
	SortName SortField = iota
	SortPID
)

func (a *App) handleMainKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return a, tea.Quit
	case "q":
		if a.keyMode != KeyModeNormal {
			a.keyMode = KeyModeNormal
			a.lastJumpInitial = 0
			return a, nil
		}
		return a, tea.Quit
	case "esc":
		a.keyMode = KeyModeNormal
		a.lastJumpInitial = 0
		return a, nil
	case "j", "down":
		return a, a.moveSelection(1)
	case "k", "up":
		return a, a.moveSelection(-1)
	case "?":
		a.mode = ModeHelp
		return a, nil
	}

	switch a.keyMode {
	case KeyModeJump:
		return a.handleJumpKey(msg)
	case KeyModeControl:
		return a.handleControlKey(msg)
	default:
		return a.handleNormalKey(msg)
	}
}

func (a *App) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "f":
		a.keyMode = KeyModeJump
		a.lastJumpInitial = 0
		return a, nil
	case "c":
		a.keyMode = KeyModeControl
		return a, nil
	case "P":
		a.mode = ModePower
		return a, fetchPowerSnapshot()
	case "H":
		return a, a.toggleUnregistered()
	}
	return a, nil
}

func (a *App) handleJumpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		a.keyMode = KeyModeControl
		a.lastJumpInitial = 0
		return a, nil
	case "n":
		return a, a.applySort(SortName)
	case "p":
		return a, a.applySort(SortPID)
	}
	if initial, ok := keyInitial(msg.String()); ok {
		return a, a.jumpToInitial(initial)
	}
	return a, nil
}

func (a *App) handleControlKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "S":
		return a, a.cmdStart()
	case "s":
		return a, a.cmdStop()
	case "a":
		return a, a.cmdEnable()
	case "d":
		return a, a.cmdDisable()
	case "D":
		return a, a.cmdDisableAndStop()
	case "R":
		return a, a.cmdRestore()
	case "r":
		return a, a.cmdRestart()
	case "l":
		return a, a.enterLogs()
	case "e":
		return a, a.editServiceConfig()
	case "E":
		return a, a.editSvcctlConfig()
	case "p":
		return a, a.cmdProbePorts()
	case "t":
		return a, a.cmdCurlTest()
	case "P":
		a.mode = ModePower
		return a, fetchPowerSnapshot()
	case "H":
		return a, a.toggleUnregistered()
	case "f":
		a.keyMode = KeyModeJump
		a.lastJumpInitial = 0
		return a, nil
	}
	return a, nil
}

func (a *App) moveSelection(delta int) tea.Cmd {
	old := a.selected
	for i := a.selected + delta; i >= 0 && i < len(a.services); i += delta {
		if a.isVisible(i) {
			a.selected = i
			break
		}
	}
	if a.selected == old {
		return nil
	}
	return a.fetchMetricsAndPreview()
}

func (a *App) toggleUnregistered() tea.Cmd {
	a.showUnregistered = !a.showUnregistered
	a.clampSelectionToVisible()
	a.lastJumpInitial = 0
	return a.fetchMetricsAndPreview()
}

func (a *App) jumpToInitial(initial rune) tea.Cmd {
	if len(a.services) == 0 {
		return nil
	}
	start := 0
	if a.lastJumpInitial == initial {
		start = a.selected + 1
	}
	for step := 0; step < len(a.services); step++ {
		idx := (start + step) % len(a.services)
		if !a.isVisible(idx) {
			continue
		}
		if serviceInitial(a.services[idx]) == initial {
			a.selected = idx
			a.lastJumpInitial = initial
			return a.fetchMetricsAndPreview()
		}
	}
	return func() tea.Msg {
		return toastMsg{text: fmt.Sprintf("no service starts with %s", strings.ToUpper(string(initial)))}
	}
}

func (a *App) applySort(field SortField) tea.Cmd {
	if a.sortField == field {
		a.sortDesc = !a.sortDesc
	} else {
		a.sortField = field
		a.sortDesc = false
	}
	a.sortServices()
	a.lastJumpInitial = 0
	return a.fetchMetricsAndPreview()
}

func (a *App) sortServices() {
	currentKey := ""
	if s := a.current(); s != nil {
		currentKey = serviceKey(s)
	}
	sort.SliceStable(a.services, func(i, j int) bool {
		return a.lessService(a.services[i], a.services[j])
	})
	if currentKey == "" {
		a.clampSelectionToVisible()
		return
	}
	for i, s := range a.services {
		if serviceKey(s) == currentKey {
			a.selected = i
			a.clampSelectionToVisible()
			return
		}
	}
	a.clampSelectionToVisible()
}

func (a *App) lessService(left, right *discover.Service) bool {
	leftName := strings.ToLower(left.Display)
	rightName := strings.ToLower(right.Display)
	if a.sortField == SortPID {
		leftPID := a.servicePID(left)
		rightPID := a.servicePID(right)
		leftRunning := leftPID > 0
		rightRunning := rightPID > 0
		if leftRunning != rightRunning {
			return leftRunning
		}
		if leftPID != rightPID {
			if a.sortDesc {
				return leftPID > rightPID
			}
			return leftPID < rightPID
		}
		return leftName < rightName
	}
	if leftName == rightName {
		return serviceKey(left) < serviceKey(right)
	}
	if a.sortDesc {
		return leftName > rightName
	}
	return leftName < rightName
}

func (a *App) servicePID(s *discover.Service) int {
	if s == nil {
		return 0
	}
	if st := a.statuses[s.Label]; st != nil {
		return st.PID
	}
	return 0
}

func serviceKey(s *discover.Service) string {
	if s == nil {
		return ""
	}
	return s.Target.WithDefaultLabel(s.Label).Key()
}

func keyInitial(key string) (rune, bool) {
	runes := []rune(key)
	if len(runes) != 1 || !unicode.IsLetter(runes[0]) {
		return 0, false
	}
	return unicode.ToLower(runes[0]), true
}

func serviceInitial(s *discover.Service) rune {
	for _, value := range []string{s.Display, s.Label} {
		for _, r := range strings.TrimSpace(value) {
			if unicode.IsLetter(r) {
				return unicode.ToLower(r)
			}
		}
	}
	return 0
}

func (a *App) keyModeLabel() string {
	switch a.keyMode {
	case KeyModeJump:
		return "JUMP"
	case KeyModeControl:
		return "CONTROL"
	default:
		return "NORMAL"
	}
}

func (a *App) sortLabel() string {
	direction := "asc"
	if a.sortDesc {
		direction = "desc"
	}
	switch a.sortField {
	case SortPID:
		return "PID " + direction
	default:
		return "name " + direction
	}
}

func (a *App) modeGuideText() string {
	switch a.keyMode {
	case KeyModeJump:
		return "A-Z jump/cycle, n sort by name, p sort by PID, enter -> CONTROL, esc/q -> NORMAL"
	case KeyModeControl:
		return "S start, s stop, a enable, d disable, D disable+stop, R restore, r restart, f -> JUMP, esc/q -> NORMAL"
	default:
		return "f -> JUMP, c -> CONTROL, j/k move, P power, ? help, q quit"
	}
}

func (a *App) modeKeyHints() []keyHint {
	switch a.keyMode {
	case KeyModeJump:
		return []keyHint{
			{"A-Z", "jump"},
			{"n", "name sort"},
			{"p", "PID sort"},
			{"enter", "control"},
			{"esc", "normal"},
		}
	case KeyModeControl:
		return []keyHint{
			{"S", "start"},
			{"s", "stop"},
			{"a", "enable"},
			{"d", "disable"},
			{"D", "disable+stop"},
			{"R", "restore"},
			{"r", "restart"},
			{"f", "jump"},
			{"esc", "normal"},
		}
	default:
		return []keyHint{
			{"f", "jump"},
			{"c", "control"},
			{"j/k", "move"},
			{"H", "hide/show"},
			{"P", "power"},
			{"?", "help"},
			{"q", "quit"},
		}
	}
}
