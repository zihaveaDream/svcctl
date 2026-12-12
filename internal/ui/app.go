package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
	"svcctl/internal/restore"
)

type Mode int

const (
	ModeMain Mode = iota
	ModeLogs
	ModeConfirm
	ModeHelp
	ModePower
	ModeProxy
)

type App struct {
	ctx    context.Context
	cancel context.CancelFunc
	jobs   tasks
	refreshState
	detailsState
	portProbeKey string
	uncertain    map[string]bool

	editID            uint64
	confirmation      editorDoneMsg
	cfg               *config.Config
	cfgPath           string
	controller        launchd.Controller
	restoreStore      *restore.Store
	services          []*discover.Service
	selected          int
	visible           []int
	filter            string
	previousFilter    string
	previousSelection string
	searching         bool
	mode              Mode
	keyMode           KeyMode
	sortField         SortField
	sortDesc          bool
	lastJumpInitial   rune
	showUnregistered  bool

	configVersion    uint64
	statuses         map[string]*launchd.Status
	statusUpdatedAt  map[string]time.Time
	statusRunID      uint64
	statusRefreshing bool

	toast        string
	toastErr     bool
	toastPending bool
	toastUntil   time.Time

	width, height int
	helpOffset    int

	proxyRunID       uint64
	proxyCancel      context.CancelFunc
	proxyTesting     bool
	proxyServiceKey  string
	proxyServiceName string
	proxyPorts       []int
	proxyNote        string
	proxyOffset      int

	portProbeRunID  uint64
	portProbeCancel context.CancelFunc

	lastChangeKey         string
	lastChange            changeResult
	serviceOperationRunID uint64
	serviceOperation      *activeServiceOperation

	logState
	powerState
	portsByKey   map[string][]int
	lastProxy    map[string]*probe.ProxyTestResult
	metricsByKey map[string]*probe.ProcMetrics
	previewByKey map[string][]string
}

type activeServiceOperation struct {
	runID   uint64
	key     string
	display string
	status  string
	pending string
}

func NewApp(cfg *config.Config, cfgPath string, controller launchd.Controller, services []*discover.Service) *App {
	restorePath, _ := restore.DefaultPath()
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{
		ctx: ctx, cancel: cancel,
		uncertain: map[string]bool{},

		cfg:              cfg,
		cfgPath:          cfgPath,
		controller:       controller,
		restoreStore:     restore.New(restorePath),
		services:         services,
		statuses:         map[string]*launchd.Status{},
		statusUpdatedAt:  map[string]time.Time{},
		logState:         logState{logCap: 1000},
		portsByKey:       map[string][]int{},
		lastProxy:        map[string]*probe.ProxyTestResult{},
		metricsByKey:     map[string]*probe.ProcMetrics{},
		previewByKey:     map[string][]string{},
		showUnregistered: cfg.ShowUnregistered,
	}
	if a.cfg.RefreshInterval <= 0 {
		a.cfg.RefreshInterval = 2 * time.Second
	}
	a.initTargets()
	a.clampSelectionToVisible()
	return a
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(
		a.tick(), a.requestStatusRefresh(false), a.readSummary(),
	)
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = m.Width, m.Height
		if a.mode == ModeLogs && a.logPaused && a.logStart()+a.logBodyHeight() >= len(a.logBuf) {
			a.logPaused = false
			a.logNew = 0
		}
		return a, nil

	case tea.KeyMsg:
		if m.Type == tea.KeyCtrlC {
			return a, tea.Quit
		}
		if a.mode == ModeHelp {
			return a.handleHelpKey(m)
		}
		if a.mode == ModeProxy {
			return a.handleProxyKey(m)
		}
		if a.mode == ModePower {
			return a, a.handlePowerKey(m)
		}
		if a.mode == ModeLogs {
			return a, a.handleLogsKey(m)
		}
		if a.mode == ModeConfirm {
			switch m.String() {
			case "y", "Y", "enter":
				a.mode = ModeMain
				if !a.editMatches(a.confirmation) {
					return a, a.staleEdit()
				}
				return a, a.cmdRestart()
			case "n", "N", "esc", "q":
				a.mode = ModeMain
				return a, nil
			}
			return a, nil
		}
		model, cmd := a.handleKey(m)
		if a.mode != ModeMain {
			a.editID++
		}
		return model, cmd

	case tickMsg:
		if m.version != a.configVersion || m.id != a.tickID {
			return a, nil
		}
		if a.mode != ModeMain && a.mode != ModeProxy {
			return a, a.tick()
		}
		return a, tea.Batch(a.tick(), a.requestStatusRefresh(false))
	case statusBatchMsg:
		return a, a.acceptBatch(m)
	case serviceStatusMsg:
		if a.applyStatus(m.key, m.sample, m.status) {
			return a, a.afterStatus()
		}
		return a, nil
	case detailDue:
		if m.id == a.detailID && m.version == a.configVersion && m.key == serviceKey(a.current()) {
			a.waitingKey = ""
			return a, a.fetchMetricsAndPreview()
		}
		return a, nil
	case summaryMsg:
		if m.id == a.summaryID && m.key == serviceKey(a.current()) && m.version == a.configVersion {
			a.summary = m
		}
		return a, nil
	case portsMsg:
		if m.runID != a.portProbeRunID || m.version != a.configVersion || m.pid != a.pidFor(m.key) || m.key != a.portProbeKey {
			return a, nil
		}
		if a.portProbeCancel != nil {
			a.portProbeCancel()
			a.portProbeCancel = nil
		}
		a.portProbeKey = ""
		if m.err != nil {
			delete(a.portsByKey, m.key)
			return a, a.setToast(m.err.Error(), true)
		}
		a.portsByKey[m.key] = m.ports
		if len(m.ports) == 0 {
			message := fmt.Sprintf(a.tr("未发现 %s 的 TCP 监听端口（PID %d）", "No TCP listening ports found for %s (PID %d)"), m.display, m.pid)
			return a, a.setToast(message, true)
		}
		message := fmt.Sprintf(a.tr("已发现 %s 的监听端口：%v", "Listening ports for %s: %v"), m.display, m.ports)
		return a, a.setToast(message, false)

	case proxyTestMsg:
		if m.runID != a.proxyRunID || m.key != a.proxyServiceKey || m.version != a.configVersion || m.pid != a.pidFor(m.key) {
			return a, nil
		}
		a.proxyTesting = false
		if a.proxyCancel != nil {
			a.proxyCancel()
			a.proxyCancel = nil
		}
		a.proxyPorts, a.proxyNote = m.ports, m.note
		a.lastProxy[m.key] = m.result
		if m.livePorts {
			a.portsByKey[m.key] = m.ports
		} else if m.pid > 0 && !m.lookupFailed {
			a.portsByKey[m.key] = []int{}
		} else {
			delete(a.portsByKey, m.key)
		}
		return a, nil

	case serviceOperationMsg:
		return a, a.finishOperation(m)
	case metricsAndPreviewMsg:
		a.acceptDetails(m)
		return a, nil
	case configReloadedMsg:
		return a, a.acceptConfig(m)
	case powerSnapshotMsg:
		return a, a.acceptPower(m)
	case toastMsg:
		return a, a.setToast(m.text, m.err)

	case clearToastMsg:
		if !a.toastUntil.IsZero() && time.Now().After(a.toastUntil) {
			a.toast = ""
			a.toastPending = false
		}
		return a, nil

	case logMessage:
		return a, m.applyLog(a)
	case editorReadyMsg:
		if a.mode != ModeMain || m.editID != a.editID {
			return a, nil
		}
		if m.target == targetServiceConfig && !a.editMatches(m.editorDoneMsg) {
			return a, a.staleEdit()
		}
		return a, m.open()
	case editorDoneMsg:
		if a.mode != ModeMain || m.editID != a.editID {
			return a, nil
		}
		a.editID++
		if m.err != nil {
			return a, func() tea.Msg { return toastMsg{text: m.err.Error(), err: true} }
		}
		if !m.wasModified {
			return a, func() tea.Msg { return toastMsg{text: "no changes"} }
		}
		if m.target == targetSvcctlConfig {
			return a, a.reloadConfig()
		}
		if !a.editMatches(m) {
			return a, a.staleEdit()
		}
		a.confirmation = m
		a.mode = ModeConfirm
		return a, nil
	}

	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return a.handleMainKey(msg)
}

func (a *App) cmdProbePorts() tea.Cmd {
	s := a.current()
	if s == nil {
		return func() tea.Msg { return toastMsg{text: "no service selected", err: true} }
	}
	a.cancelPortProbe()
	st := a.statuses[serviceKey(s)]
	if st == nil || st.PID == 0 {
		return func() tea.Msg { return toastMsg{text: "no PID", err: true} }
	}
	ctx, cancel := context.WithTimeout(a.ctx, 4*time.Second)
	a.portProbeCancel = cancel
	pid, label, display := st.PID, s.Label, s.Display
	runID, key, version := a.portProbeRunID, serviceKey(s), a.configVersion
	a.portProbeKey = key
	a.setPendingToast(fmt.Sprintf(a.tr("正在探测 %s 的监听端口…", "Discovering listening ports for %s…"), display))
	return a.jobs.command(func() tea.Msg {
		defer cancel()
		ports, err := probe.PortsContext(ctx, pid)
		return portsMsg{key: key, version: version, runID: runID, label: label, display: display, pid: pid, ports: ports, err: err}
	})
}

func (a *App) cancelPortProbe() {
	if a.portProbeCancel != nil {
		a.portProbeCancel()
		a.portProbeCancel = nil
	}
	a.portProbeKey = ""
	a.portProbeRunID++
}

func (a *App) setPendingToast(text string) {
	a.toast = text
	a.toastErr = false
	a.toastPending = true
	a.toastUntil = time.Time{}
}

func (a *App) setToast(text string, isError bool) tea.Cmd {
	a.toast = text
	a.toastErr = isError
	a.toastPending = false
	a.toastUntil = time.Now().Add(3 * time.Second)
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearToastMsg{} })
}

func (a *App) View() string {
	if a.mode == ModeHelp {
		return a.renderHelp()
	}
	if a.mode == ModePower {
		return a.renderPower()
	}
	if a.mode == ModeProxy {
		return a.renderProxy()
	}
	if a.mode == ModeLogs {
		return a.renderLogs()
	}
	if a.mode == ModeConfirm {
		return a.renderConfirmation()
	}
	if a.compactMain() {
		return a.renderCompactMain()
	}
	footerHeight := a.mainFooterHeight()
	bodyHeight := a.mainBodyHeight(footerHeight)
	left := a.renderList(bodyHeight)
	right := a.renderDetail(bodyHeight)
	body := lipglossJoin(left, right)

	bodyWidth := lipgloss.Width(body)
	footer := a.renderFooter(bodyWidth)

	return a.renderFrame(fmt.Sprintf("%s\n%s", body, footer))
}

func lipglossJoin(a, b string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, a, " ", b)
}

func (a *App) renderFooter(width int) string {
	width = a.footerWidth(width)
	bar := a.renderStatusBar(width)
	if hint := a.filterHint(); hint != "" {
		bar = truncate(hint, width) + "\n" + bar
	}
	if a.toast == "" {
		return bar
	}
	style := styleToastOK
	if a.toastPending {
		style = styleToastPending
	} else if a.toastErr {
		style = styleToastErr
	}
	return style.Render(truncate(cleanProxyText(a.localizeToast(a.toast)), width-2)) + "\n" + bar
}
