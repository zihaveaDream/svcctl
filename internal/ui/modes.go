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
	if a.searching && msg.Type != tea.KeyCtrlC {
		return a, a.searchKey(msg)
	}
	// Bubble Tea can group consecutive printable keys into one event.
	// Only unpack pure navigation, never pasted text or service actions.
	if msg.Type == tea.KeyRunes && !msg.Alt && !msg.Paste && len(msg.Runes) > 1 {
		pos := sort.SearchInts(a.visible, a.selected)
		if pos == len(a.visible) {
			return a, nil
		}
		for _, r := range msg.Runes {
			switch r {
			case 'j':
				pos = min(pos+1, len(a.visible)-1)
			case 'k':
				pos = max(0, pos-1)
			default:
				return a, nil
			}
		}
		if a.visible[pos] == a.selected {
			return a, nil
		}
		a.selected = a.visible[pos]
		return a, a.selectionChanged()
	}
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
		a.helpOffset = 0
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
		return a, a.fetchPowerSnapshot()
	case "H":
		return a, a.toggleUnregistered()
	}
	return a, nil
}

func (a *App) handleJumpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "/":
		a.pendingSelection = ""
		a.searching = true
		a.previousFilter, a.previousSelection = a.filter, serviceKey(a.current())
		a.filter = ""
		a.clampSelectionToVisible()
		return a, nil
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
	if strings.Contains("SsadDRreptl", msg.String()) && len(msg.String()) == 1 {
		if s := a.current(); !s.Operable() {
			return a, func() tea.Msg { return toastMsg{text: "no service selected", err: true} }
		}
	}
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
		return a, a.fetchPowerSnapshot()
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
	return a.selectionChanged()
}

func (a *App) toggleUnregistered() tea.Cmd {
	a.showUnregistered = !a.showUnregistered
	a.clampSelectionToVisible()
	a.lastJumpInitial = 0
	return a.selectionChanged()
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
			return a.selectionChanged()
		}
	}
	message := fmt.Sprintf(a.tr("没有以 %s 开头的服务", "no service starts with %s"), strings.ToUpper(string(initial)))
	return func() tea.Msg {
		return toastMsg{text: message}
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
	return a.selectionChanged()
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
		if leftName == rightName {
			return serviceKey(left) < serviceKey(right)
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
	if st := a.statuses[serviceKey(s)]; st != nil {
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
	direction := a.tr("升序", "asc")
	if a.sortDesc {
		direction = a.tr("降序", "desc")
	}
	switch a.sortField {
	case SortPID:
		return "PID " + direction
	default:
		return a.tr("名称 ", "name ") + direction
	}
}

func (a *App) modeGuideText() string {
	if a.searching {
		return a.tr("输入名称、标签、state: 或 domain: 条件。Enter 应用，Esc 取消", "Type a name, label, state: or domain: filter. Enter applies, Esc cancels.")
	}
	switch a.keyMode {
	case KeyModeJump:
		return a.tr("/ 筛选，A-Z 首字母跳转/循环，n 名称排序，p PID 排序，enter 进入 CONTROL，esc/q 返回 NORMAL", "/ filter, A-Z jump/cycle, n sort by name, p sort by PID, enter -> CONTROL, esc/q -> NORMAL")
	case KeyModeControl:
		return a.tr("t 代理测试，p 端口探测；完整操作见下方；f 进入 JUMP，esc/q 返回 NORMAL", "t proxy test, p ports; all actions below; f -> JUMP, esc/q -> NORMAL")
	default:
		return a.tr("f 进入 JUMP 跳转，c 进入 CONTROL（服务操作、端口、代理、日志、编辑），? 全部快捷键", "f -> JUMP, c -> CONTROL (service actions, ports, proxy, logs, edit), ? all keys")
	}
}

func (a *App) modeKeyHints() []keyHint {
	if a.searching {
		return []keyHint{{"Enter", a.tr("应用", "apply")}, {"Esc", a.tr("取消", "cancel")}, {"Backspace", a.tr("删除", "erase")}}
	}
	switch a.keyMode {
	case KeyModeJump:
		return []keyHint{
			{"A-Z", a.tr("跳转", "jump")},
			{"/", a.tr("筛选", "filter")},
			{"n", a.tr("名称排序", "name sort")},
			{"p", a.tr("PID 排序", "PID sort")},
			{"enter", a.tr("控制模式", "control")},
			{"j/k ↑/↓", a.tr("移动", "move")},
			{"esc/q", a.tr("常规模式", "normal")},
			{"?", a.tr("帮助", "help")},
			{"ctrl+c", a.tr("退出", "quit")},
		}
	case KeyModeControl:
		return []keyHint{
			{"S", a.tr("启动", "start")},
			{"s", a.tr("停止", "stop")},
			{"a", a.tr("启用", "enable")},
			{"d", a.tr("禁用", "disable")},
			{"D", a.tr("禁用并停止", "disable+stop")},
			{"R", a.tr("恢复", "restore")},
			{"r", a.tr("重启", "restart")},
			{"p", a.tr("端口", "ports")},
			{"t", a.tr("代理测试", "proxy test")},
			{"l", a.tr("日志", "logs")},
			{"e", a.tr("服务配置", "service config")},
			{"E", a.tr("svcctl 配置", "svcctl config")},
			{"P", a.tr("耗电诊断", "power")},
			{"H", a.tr("显示/隐藏", "hide/show")},
			{"f", a.tr("跳转", "jump")},
			{"j/k ↑/↓", a.tr("移动", "move")},
			{"esc/q", a.tr("常规模式", "normal")},
			{"?", a.tr("帮助", "help")},
			{"ctrl+c", a.tr("退出", "quit")},
		}
	default:
		return []keyHint{
			{"f", a.tr("跳转", "jump")},
			{"c", a.tr("控制模式", "control")},
			{"j/k ↑/↓", a.tr("移动", "move")},
			{"H", a.tr("显示/隐藏", "hide/show")},
			{"P", a.tr("耗电诊断", "power")},
			{"?", a.tr("帮助", "help")},
			{"q/ctrl+c", a.tr("退出", "quit")},
		}
	}
}
