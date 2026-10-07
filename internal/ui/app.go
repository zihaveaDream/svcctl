package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/power"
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
	cfg              *config.Config
	cfgPath          string
	controller       launchd.Controller
	restoreStore     *restore.Store
	services         []*discover.Service
	selected         int
	mode             Mode
	keyMode          KeyMode
	sortField        SortField
	sortDesc         bool
	lastJumpInitial  rune
	showUnregistered bool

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

	serviceOperationRunID uint64
	serviceOperation      *activeServiceOperation

	// per-service ctx for log streaming
	logCtx    context.Context
	logCancel context.CancelFunc
	logBuf    []string
	logCap    int
	logSource string // "stdout" or "stderr"
	logCh     <-chan string

	portsByLabel   map[string][]int
	lastProxy      map[string]*probe.ProxyTestResult
	metricsByLabel map[string]*probe.ProcMetrics
	previewByLabel map[string][]string
	powerSnapshot  *power.Snapshot
	powerErr       string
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
	a := &App{
		cfg:              cfg,
		cfgPath:          cfgPath,
		controller:       controller,
		restoreStore:     restore.New(restorePath),
		services:         services,
		statuses:         map[string]*launchd.Status{},
		statusUpdatedAt:  map[string]time.Time{},
		logCap:           1000,
		portsByLabel:     map[string][]int{},
		lastProxy:        map[string]*probe.ProxyTestResult{},
		metricsByLabel:   map[string]*probe.ProcMetrics{},
		previewByLabel:   map[string][]string{},
		showUnregistered: cfg.ShowUnregistered,
	}
	if a.cfg.RefreshInterval == 0 {
		a.cfg.RefreshInterval = 2 * time.Second
	}
	return a
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(a.cfg.RefreshInterval),
		a.requestStatusRefresh(false),
	)
}

func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
}

func (a *App) requestStatusRefresh(force bool) tea.Cmd {
	if a.statusRefreshing && !force {
		return nil
	}
	a.statusRunID++
	runID := a.statusRunID
	a.statusRefreshing = true
	return fetchStatuses(a.controller, a.services, runID)
}

func fetchStatuses(c launchd.Controller, svcs []*discover.Service, runID uint64) tea.Cmd {
	return func() tea.Msg {
		m := map[string]*launchd.Status{}
		if snapshotter, ok := c.(launchd.Snapshotter); ok {
			targets := make([]launchd.Target, 0, len(svcs))
			for _, s := range svcs {
				if !s.Missing {
					targets = append(targets, s.Target.WithDefaultLabel(s.Label))
				}
			}
			snapshot := snapshotter.Snapshot(targets)
			for _, s := range svcs {
				target := s.Target.WithDefaultLabel(s.Label)
				if s.Missing {
					m[s.Label] = &launchd.Status{Label: s.Label, Target: target, State: launchd.StateInvalid, Enabled: true}
					continue
				}
				status := snapshot[target.Key()]
				if status == nil {
					status = &launchd.Status{Label: s.Label, Target: target, State: launchd.StateUnknown, Enabled: true}
				}
				m[s.Label] = status
			}
			return statusBatchMsg{runID: runID, statuses: m}
		}
		for _, s := range svcs {
			target := s.Target.WithDefaultLabel(s.Label)
			if s.Missing {
				m[s.Label] = &launchd.Status{Label: s.Label, Target: target, State: launchd.StateInvalid, Enabled: true}
				continue
			}
			st, err := c.Status(target)
			if err != nil {
				m[s.Label] = &launchd.Status{Label: s.Label, Target: target, State: launchd.StateUnknown, Enabled: true}
				continue
			}
			enabled, err := c.IsEnabled(target)
			if err == nil {
				st.Enabled = enabled
			}
			m[s.Label] = st
		}
		return statusBatchMsg{runID: runID, statuses: m}
	}
}

func fetchServiceStatus(c launchd.Controller, label string, target launchd.Target) tea.Cmd {
	return func() tea.Msg {
		status, err := c.Status(target)
		if err != nil {
			status = &launchd.Status{Label: label, Target: target, State: launchd.StateUnknown, Enabled: true}
		} else if enabled, enabledErr := c.IsEnabled(target); enabledErr == nil {
			status.Enabled = enabled
		}
		return serviceStatusMsg{label: label, status: status}
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = m.Width, m.Height
		return a, nil

	case tea.KeyMsg:
		if a.mode == ModeHelp {
			return a.handleHelpKey(m)
		}
		if a.mode == ModeProxy {
			return a.handleProxyKey(m)
		}
		if a.mode == ModePower {
			switch m.String() {
			case "q", "esc":
				a.mode = ModeMain
				return a, nil
			case "r":
				return a, fetchPowerSnapshot()
			}
			return a, nil
		}
		if a.mode == ModeLogs {
			switch m.String() {
			case "q", "esc":
				a.exitLogs()
				return a, nil
			case "f":
				if a.logSource == "stderr" {
					a.logSource = "stdout"
				} else {
					a.logSource = "stderr"
				}
				return a, a.enterLogs()
			}
			return a, nil
		}
		if a.mode == ModeConfirm {
			switch m.String() {
			case "y", "Y", "enter":
				a.mode = ModeMain
				return a, a.cmdRestart()
			case "n", "N", "esc", "q":
				a.mode = ModeMain
				return a, nil
			}
			return a, nil
		}
		return a.handleKey(m)

	case tickMsg:
		if a.mode != ModeMain && a.mode != ModeProxy {
			return a, tickCmd(a.cfg.RefreshInterval)
		}
		refresh := a.requestStatusRefresh(false)
		if refresh == nil {
			return a, tickCmd(a.cfg.RefreshInterval)
		}
		return a, tea.Batch(tickCmd(a.cfg.RefreshInterval), refresh)

	case statusBatchMsg:
		if m.runID != a.statusRunID {
			return a, nil
		}
		a.statusRefreshing = false
		updatedAt := time.Now()
		for k, v := range m.statuses {
			a.statuses[k] = v
			a.statusUpdatedAt[k] = updatedAt
		}
		if a.sortField == SortPID {
			a.sortServices()
		}
		if a.mode == ModeProxy {
			return a, nil
		}
		return a, a.fetchMetricsAndPreview()

	case serviceStatusMsg:
		if m.status != nil {
			a.statuses[m.label] = m.status
			a.statusUpdatedAt[m.label] = time.Now()
		}
		if a.sortField == SortPID {
			a.sortServices()
		}
		if current := a.current(); current != nil && current.Label == m.label && a.mode == ModeMain {
			return a, a.fetchMetricsAndPreview()
		}
		return a, nil

	case portsMsg:
		if m.runID != a.portProbeRunID {
			return a, nil
		}
		if a.portProbeCancel != nil {
			a.portProbeCancel()
			a.portProbeCancel = nil
		}
		if m.err != nil {
			return a, a.setToast(m.err.Error(), true)
		}
		a.portsByLabel[m.label] = m.ports
		if len(m.ports) == 0 {
			message := fmt.Sprintf(a.tr("未发现 %s 的 TCP 监听端口（PID %d）", "No TCP listening ports found for %s (PID %d)"), m.display, m.pid)
			return a, a.setToast(message, true)
		}
		message := fmt.Sprintf(a.tr("已发现 %s 的监听端口：%v", "Listening ports for %s: %v"), m.display, m.ports)
		return a, a.setToast(message, false)

	case proxyTestMsg:
		if m.runID != a.proxyRunID || m.key != a.proxyServiceKey {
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
			a.portsByLabel[m.label] = m.ports
		}
		return a, nil

	case serviceOperationMsg:
		if a.serviceOperation == nil || m.runID != a.serviceOperation.runID || m.key != a.serviceOperation.key {
			return a, nil
		}
		a.serviceOperation = nil
		toastCmd := a.setToast(m.result.text, m.result.err)
		return a, tea.Batch(toastCmd, fetchServiceStatus(a.controller, m.label, m.target))

	case metricsAndPreviewMsg:
		if m.metrics != nil {
			a.metricsByLabel[m.label] = m.metrics
		}
		a.previewByLabel[m.label] = m.preview
		return a, nil

	case configReloadedMsg:
		if m.err != nil {
			return a, func() tea.Msg { return toastMsg{text: "reload config: " + m.err.Error(), err: true} }
		}
		selectedKey := serviceKey(a.current())
		a.cfg, a.services = m.cfg, m.services
		a.showUnregistered = m.cfg.ShowUnregistered
		a.selected = 0
		for i, s := range a.services {
			if serviceKey(s) == selectedKey {
				a.selected = i
				break
			}
		}
		a.sortServices()
		a.clampSelectionToVisible()
		a.helpOffset, a.lastJumpInitial = 0, 0
		return a, tea.Batch(a.requestStatusRefresh(true), func() tea.Msg {
			return toastMsg{text: "config reloaded"}
		})

	case powerSnapshotMsg:
		if m.err != nil {
			a.powerErr = m.err.Error()
			return a, nil
		}
		a.powerErr = ""
		a.powerSnapshot = m.snapshot
		return a, nil

	case toastMsg:
		return a, a.setToast(m.text, m.err)

	case clearToastMsg:
		if !a.toastUntil.IsZero() && time.Now().After(a.toastUntil) {
			a.toast = ""
			a.toastPending = false
		}
		return a, nil

	case logLineMsg:
		a.logBuf = append(a.logBuf, m.line)
		if len(a.logBuf) > a.logCap {
			a.logBuf = a.logBuf[len(a.logBuf)-a.logCap:]
		}
		return a, readLogLine(m.label, a.logCh)

	case logStreamClosedMsg:
		return a, nil

	case editorDoneMsg:
		if m.err != nil {
			return a, func() tea.Msg { return toastMsg{text: m.err.Error(), err: true} }
		}
		if !m.wasModified {
			return a, func() tea.Msg { return toastMsg{text: "no changes"} }
		}
		if m.target == targetSvcctlConfig {
			return a, reloadConfigCmd(a.cfgPath)
		}
		a.mode = ModeConfirm
		return a, nil
	}

	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return a.handleMainKey(msg)
}

// isVisible reports whether the service at index i should be rendered
// given the current showUnregistered setting.
func (a *App) isVisible(i int) bool {
	if i < 0 || i >= len(a.services) {
		return false
	}
	s := a.services[i]
	return s.Registered || a.showUnregistered
}

// clampSelectionToVisible moves the selection to the nearest visible
// service if the currently-selected row is now hidden. Falls back to 0
// when no service is visible.
func (a *App) clampSelectionToVisible() {
	if a.isVisible(a.selected) {
		return
	}
	// Try forward first, then backward.
	for i := a.selected + 1; i < len(a.services); i++ {
		if a.isVisible(i) {
			a.selected = i
			return
		}
	}
	for i := a.selected - 1; i >= 0; i-- {
		if a.isVisible(i) {
			a.selected = i
			return
		}
	}
	a.selected = 0
}

func (a *App) cmdStart() tea.Cmd {
	s := a.current()
	if s == nil || s.PlistPath == "" {
		return func() tea.Msg { return toastMsg{text: "no plist for service", err: true} }
	}
	target, plistPath, display := s.Target.WithDefaultLabel(s.Label), s.PlistPath, s.Display
	record, cached := a.cachedRestorePoint(s)
	return a.beginServiceOperation(s, a.tr("正在启动", "Starting"), func() toastMsg {
		if err := a.saveRestorePoint(s, record, cached); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Enable(target); err != nil {
			return toastMsg{text: "enable: " + err.Error(), err: true}
		}
		if err := a.controller.Start(target, plistPath); err != nil {
			return toastMsg{text: "start: " + err.Error(), err: true}
		}
		return toastMsg{text: "started " + display}
	})
}

func (a *App) cmdStop() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	target, display := s.Target.WithDefaultLabel(s.Label), s.Display
	record, cached := a.cachedRestorePoint(s)
	return a.beginServiceOperation(s, a.tr("正在停止", "Stopping"), func() toastMsg {
		if err := a.saveRestorePoint(s, record, cached); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Stop(target); err != nil {
			return toastMsg{text: "stop: " + err.Error(), err: true}
		}
		return toastMsg{text: "stopped " + display}
	})
}

func (a *App) cmdEnable() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	target, display := s.Target.WithDefaultLabel(s.Label), s.Display
	record, cached := a.cachedRestorePoint(s)
	return a.beginServiceOperation(s, a.tr("正在启用", "Enabling"), func() toastMsg {
		if err := a.saveRestorePoint(s, record, cached); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Enable(target); err != nil {
			return toastMsg{text: "enable: " + err.Error(), err: true}
		}
		return toastMsg{text: "enabled " + display}
	})
}

func (a *App) cmdDisable() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	target, display := s.Target.WithDefaultLabel(s.Label), s.Display
	record, cached := a.cachedRestorePoint(s)
	return a.beginServiceOperation(s, a.tr("正在禁用", "Disabling"), func() toastMsg {
		if err := a.saveRestorePoint(s, record, cached); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Disable(target); err != nil {
			return toastMsg{text: "disable: " + err.Error(), err: true}
		}
		return toastMsg{text: "disabled " + display}
	})
}

func (a *App) cmdDisableAndStop() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	target, display := s.Target.WithDefaultLabel(s.Label), s.Display
	record, cached := a.cachedRestorePoint(s)
	return a.beginServiceOperation(s, a.tr("正在禁用并停止", "Disabling and stopping"), func() toastMsg {
		if err := a.saveRestorePoint(s, record, cached); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Disable(target); err != nil {
			return toastMsg{text: "disable: " + err.Error(), err: true}
		}
		if err := a.controller.Stop(target); err != nil {
			return toastMsg{text: "stop: " + err.Error(), err: true}
		}
		return toastMsg{text: "disabled and stopped " + display}
	})
}

func (a *App) cmdRestore() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	target, display := s.Target.WithDefaultLabel(s.Label), s.Display
	return a.beginServiceOperation(s, a.tr("正在恢复", "Restoring"), func() toastMsg {
		record, ok, err := a.restoreStore.Get(target)
		if err != nil {
			return toastMsg{text: "restore load: " + err.Error(), err: true}
		}
		if !ok {
			return toastMsg{text: "no restore point for " + display, err: true}
		}
		if err := a.controller.Restore(record.LaunchdRecord()); err != nil {
			return toastMsg{text: "restore: " + err.Error(), err: true}
		}
		if err := a.restoreStore.Delete(target); err != nil {
			return toastMsg{text: "restore cleanup: " + err.Error(), err: true}
		}
		return toastMsg{text: "restored " + display}
	})
}

func (a *App) cmdRestart() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	target, display := s.Target.WithDefaultLabel(s.Label), s.Display
	return a.beginServiceOperation(s, a.tr("正在重启", "Restarting"), func() toastMsg {
		if err := a.controller.Restart(target); err != nil {
			return toastMsg{text: "restart: " + err.Error(), err: true}
		}
		return toastMsg{text: "restarted " + display}
	})
}

func (a *App) beginServiceOperation(s *discover.Service, status string, operation func() toastMsg) tea.Cmd {
	if a.serviceOperation != nil {
		a.setPendingToast(a.serviceOperation.pending)
		return nil
	}
	a.serviceOperationRunID++
	target := s.Target.WithDefaultLabel(s.Label)
	pending := fmt.Sprintf("%s %s…", status, s.Display)
	a.serviceOperation = &activeServiceOperation{
		runID:   a.serviceOperationRunID,
		key:     serviceKey(s),
		display: s.Display,
		status:  status + "…",
		pending: pending,
	}
	a.setPendingToast(pending)
	runID, key, label := a.serviceOperation.runID, a.serviceOperation.key, s.Label
	return func() tea.Msg {
		return serviceOperationMsg{
			runID:  runID,
			key:    key,
			label:  label,
			target: target,
			result: operation(),
		}
	}
}

func (a *App) cachedRestorePoint(s *discover.Service) (restore.Record, bool) {
	status := a.statuses[s.Label]
	updatedAt := a.statusUpdatedAt[s.Label]
	if status == nil || status.State == launchd.StateUnknown || status.State == launchd.StateInvalid ||
		updatedAt.IsZero() || time.Since(updatedAt) > 5*time.Second {
		return restore.Record{}, false
	}
	return restore.Record{
		Target:     s.Target.WithDefaultLabel(s.Label),
		PlistPath:  s.PlistPath,
		WasEnabled: status.Enabled,
		WasRunning: status.State == launchd.StateRunning,
	}, true
}

func (a *App) saveRestorePoint(s *discover.Service, cached restore.Record, ok bool) error {
	if ok {
		return a.restoreStore.Put(cached)
	}
	target := s.Target.WithDefaultLabel(s.Label)
	st, err := a.controller.Status(target)
	if err != nil {
		return err
	}
	enabled, err := a.controller.IsEnabled(target)
	if err != nil {
		return err
	}
	return a.restoreStore.Put(restore.Record{
		Target:     target,
		PlistPath:  s.PlistPath,
		WasEnabled: enabled,
		WasRunning: st.State == launchd.StateRunning,
	})
}

func (a *App) current() *discover.Service {
	if a.selected < 0 || a.selected >= len(a.services) {
		return nil
	}
	return a.services[a.selected]
}

func (a *App) cmdProbePorts() tea.Cmd {
	s := a.current()
	if s == nil {
		return func() tea.Msg { return toastMsg{text: "no service selected", err: true} }
	}
	a.cancelPortProbe()
	st := a.statuses[s.Label]
	if st == nil || st.PID == 0 {
		return func() tea.Msg { return toastMsg{text: "no PID", err: true} }
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	a.portProbeCancel = cancel
	pid, label, display := st.PID, s.Label, s.Display
	runID := a.portProbeRunID
	a.setPendingToast(fmt.Sprintf(a.tr("正在探测 %s 的监听端口…", "Discovering listening ports for %s…"), display))
	return func() tea.Msg {
		defer cancel()
		ports, err := probe.PortsContext(ctx, pid)
		return portsMsg{runID: runID, label: label, display: display, pid: pid, ports: ports, err: err}
	}
}

func (a *App) cancelPortProbe() {
	if a.portProbeCancel != nil {
		a.portProbeCancel()
		a.portProbeCancel = nil
	}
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

func (a *App) fetchMetricsAndPreview() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	st := a.statuses[s.Label]
	label := s.Label
	stderrLog := s.StderrLog
	stdoutLog := s.StdoutLog
	previewLines := a.cfg.LogPreviewLines
	if previewLines <= 0 {
		previewLines = 5
	}
	pid := 0
	if st != nil {
		pid = st.PID
	}
	return func() tea.Msg {
		var m *probe.ProcMetrics
		if pid > 0 {
			m, _ = probe.Metrics(pid)
		}
		preview := tailLines(stderrLog, previewLines)
		if len(preview) == 0 {
			preview = tailLines(stdoutLog, previewLines)
		}
		return metricsAndPreviewMsg{label: label, metrics: m, preview: preview}
	}
}

func tailLines(path string, n int) []string {
	if path == "" || n <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() <= 0 {
		return nil
	}
	data, err := readTailBytes(f, st.Size(), n)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func reloadConfigCmd(path string) tea.Cmd {
	return func() tea.Msg {
		cfg, err := config.Read(path)
		if err != nil {
			return configReloadedMsg{err: err}
		}
		plists, err := discover.ScanAll(cfg.ScanDirs)
		if err != nil {
			return configReloadedMsg{err: fmt.Errorf("scan: %w", err)}
		}
		return configReloadedMsg{cfg: cfg, services: discover.Merge(plists, cfg)}
	}
}

func fetchPowerSnapshot() tea.Cmd {
	return func() tea.Msg {
		snapshot, err := power.Capture()
		return powerSnapshotMsg{snapshot: snapshot, err: err}
	}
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
		return a.renderFrame(a.tr("配置已修改。立即重启服务？[y/N]", "Config changed. Restart service now? [y/N]"))
	}
	if len(a.services) == 0 {
		return a.renderFrame(a.tr("未找到服务。请将 *.plist 放入 ~/Library/LaunchAgents，或检查 svcctl 配置的 exclude_prefixes。", "No services found. Drop a *.plist into ~/Library/LaunchAgents, or check exclude_prefixes in svcctl config."))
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
	if a.toast == "" {
		return bar
	}
	style := styleToastOK
	if a.toastPending {
		style = styleToastPending
	} else if a.toastErr {
		style = styleToastErr
	}
	return style.Render(truncate(a.localizeToast(a.toast), width-2)) + "\n" + bar
}
