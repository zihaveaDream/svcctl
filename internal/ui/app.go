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

	statuses map[string]*launchd.Status

	toast      string
	toastErr   bool
	toastUntil time.Time

	width, height int

	// per-service ctx for log streaming
	logCtx    context.Context
	logCancel context.CancelFunc
	logBuf    []string
	logCap    int
	logSource string // "stdout" or "stderr"
	logCh     <-chan string

	portsByLabel   map[string][]int
	lastCurl       map[string]*probe.CurlResult
	metricsByLabel map[string]*probe.ProcMetrics
	previewByLabel map[string][]string
	powerSnapshot  *power.Snapshot
	powerErr       string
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
		logCap:           1000,
		portsByLabel:     map[string][]int{},
		lastCurl:         map[string]*probe.CurlResult{},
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
		fetchStatuses(a.controller, a.services),
	)
}

func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
}

func fetchStatuses(c launchd.Controller, svcs []*discover.Service) tea.Cmd {
	return func() tea.Msg {
		m := map[string]*launchd.Status{}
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
		return statusBatchMsg{statuses: m}
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = m.Width, m.Height
		return a, nil

	case tea.KeyMsg:
		if a.mode == ModeHelp {
			a.mode = ModeMain
			return a, nil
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
		if a.mode != ModeMain {
			return a, tickCmd(a.cfg.RefreshInterval)
		}
		return a, tea.Batch(tickCmd(a.cfg.RefreshInterval), fetchStatuses(a.controller, a.services))

	case statusBatchMsg:
		for k, v := range m.statuses {
			a.statuses[k] = v
		}
		if a.sortField == SortPID {
			a.sortServices()
		}
		return a, a.fetchMetricsAndPreview()

	case portsMsg:
		a.portsByLabel[m.label] = m.ports
		return a, nil

	case curlMsg:
		a.lastCurl[m.label] = m.result
		text := fmt.Sprintf("curl %s: %d in %s", m.label, m.result.HTTPCode, m.result.Duration.Round(time.Millisecond))
		if m.result.Err != "" {
			text = "curl " + m.label + ": " + m.result.Err
			return a, func() tea.Msg { return toastMsg{text: text, err: true} }
		}
		return a, func() tea.Msg { return toastMsg{text: text} }

	case metricsAndPreviewMsg:
		if m.metrics != nil {
			a.metricsByLabel[m.label] = m.metrics
		}
		a.previewByLabel[m.label] = m.preview
		return a, nil

	case powerSnapshotMsg:
		if m.err != nil {
			a.powerErr = m.err.Error()
			return a, nil
		}
		a.powerErr = ""
		a.powerSnapshot = m.snapshot
		return a, nil

	case toastMsg:
		a.toast = m.text
		a.toastErr = m.err
		a.toastUntil = time.Now().Add(3 * time.Second)
		return a, tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearToastMsg{} })

	case clearToastMsg:
		if time.Now().After(a.toastUntil) {
			a.toast = ""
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
			return a, reloadConfigCmd(a)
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
	return func() tea.Msg {
		if err := a.saveRestorePoint(s); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		target := s.Target.WithDefaultLabel(s.Label)
		if err := a.controller.Enable(target); err != nil {
			return toastMsg{text: "enable: " + err.Error(), err: true}
		}
		if err := a.controller.Start(target, s.PlistPath); err != nil {
			return toastMsg{text: "start: " + err.Error(), err: true}
		}
		return toastMsg{text: "started " + s.Display}
	}
}

func (a *App) cmdStop() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := a.saveRestorePoint(s); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Stop(s.Target.WithDefaultLabel(s.Label)); err != nil {
			return toastMsg{text: "stop: " + err.Error(), err: true}
		}
		return toastMsg{text: "stopped " + s.Display}
	}
}

func (a *App) cmdEnable() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := a.saveRestorePoint(s); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Enable(s.Target.WithDefaultLabel(s.Label)); err != nil {
			return toastMsg{text: "enable: " + err.Error(), err: true}
		}
		return toastMsg{text: "enabled " + s.Display}
	}
}

func (a *App) cmdDisable() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := a.saveRestorePoint(s); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		if err := a.controller.Disable(s.Target.WithDefaultLabel(s.Label)); err != nil {
			return toastMsg{text: "disable: " + err.Error(), err: true}
		}
		return toastMsg{text: "disabled " + s.Display}
	}
}

func (a *App) cmdDisableAndStop() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := a.saveRestorePoint(s); err != nil {
			return toastMsg{text: "save restore: " + err.Error(), err: true}
		}
		target := s.Target.WithDefaultLabel(s.Label)
		if err := a.controller.Disable(target); err != nil {
			return toastMsg{text: "disable: " + err.Error(), err: true}
		}
		if err := a.controller.Stop(target); err != nil {
			return toastMsg{text: "stop: " + err.Error(), err: true}
		}
		return toastMsg{text: "disabled and stopped " + s.Display}
	}
}

func (a *App) cmdRestore() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		target := s.Target.WithDefaultLabel(s.Label)
		record, ok, err := a.restoreStore.Get(target)
		if err != nil {
			return toastMsg{text: "restore load: " + err.Error(), err: true}
		}
		if !ok {
			return toastMsg{text: "no restore point for " + s.Display, err: true}
		}
		if err := a.controller.Restore(record.LaunchdRecord()); err != nil {
			return toastMsg{text: "restore: " + err.Error(), err: true}
		}
		if err := a.restoreStore.Delete(target); err != nil {
			return toastMsg{text: "restore cleanup: " + err.Error(), err: true}
		}
		return toastMsg{text: "restored " + s.Display}
	}
}

func (a *App) cmdRestart() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := a.controller.Restart(s.Target.WithDefaultLabel(s.Label)); err != nil {
			return toastMsg{text: "restart: " + err.Error(), err: true}
		}
		return toastMsg{text: "restarted " + s.Display}
	}
}

func (a *App) saveRestorePoint(s *discover.Service) error {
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
		return nil
	}
	st := a.statuses[s.Label]
	if st == nil || st.PID == 0 {
		return func() tea.Msg { return toastMsg{text: "no PID", err: true} }
	}
	pid := st.PID
	label := s.Label
	return func() tea.Msg {
		ports, err := probe.Ports(pid)
		if err != nil {
			return toastMsg{text: "lsof: " + err.Error(), err: true}
		}
		return portsMsg{label: label, ports: ports}
	}
}

func (a *App) cmdCurlTest() tea.Cmd {
	s := a.current()
	if s == nil || s.Proxy == "" {
		return func() tea.Msg { return toastMsg{text: "no proxy configured; set it in svcctl config", err: true} }
	}
	proxy := s.Proxy
	label := s.Label
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		res := probe.Curl(ctx, proxy, probe.DefaultCurlURL, 5*time.Second)
		return curlMsg{label: label, result: res}
	}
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

func reloadConfigCmd(a *App) tea.Cmd {
	return func() tea.Msg {
		cfg, err := config.Read(a.cfgPath)
		if err != nil {
			return toastMsg{text: "reload config: " + err.Error(), err: true}
		}
		a.cfg = cfg
		plists, _ := discover.ScanAll(cfg.ScanDirs)
		a.services = discover.Merge(plists, cfg)
		return toastMsg{text: "config reloaded"}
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
	if a.mode == ModeLogs {
		return a.renderLogs()
	}
	if a.mode == ModeConfirm {
		return a.renderFrame("Config changed. Restart service now? [y/N]")
	}
	if len(a.services) == 0 {
		return a.renderFrame("No services found. Drop a *.plist into ~/Library/LaunchAgents, or check exclude_prefixes in svcctl config.")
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
	bar := a.renderStatusBar(width)
	if a.toast == "" {
		return bar
	}
	style := styleToastOK
	if a.toastErr {
		style = styleToastErr
	}
	return style.Render(truncate(a.toast, width-2)) + "\n" + bar
}
