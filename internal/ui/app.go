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
	"svcctl/internal/probe"
)

type Mode int

const (
	ModeMain Mode = iota
	ModeLogs
	ModeConfirm
	ModeHelp
)

type App struct {
	cfg              *config.Config
	cfgPath          string
	controller       launchd.Controller
	services         []*discover.Service
	selected         int
	mode             Mode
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
}

func NewApp(cfg *config.Config, cfgPath string, controller launchd.Controller, services []*discover.Service) *App {
	a := &App{
		cfg:              cfg,
		cfgPath:          cfgPath,
		controller:       controller,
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
		tickCmd(0),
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
			if s.Missing {
				m[s.Label] = &launchd.Status{Label: s.Label, State: launchd.StateInvalid}
				continue
			}
			st, err := c.Status(s.Label)
			if err != nil {
				m[s.Label] = &launchd.Status{Label: s.Label, State: launchd.StateUnknown}
				continue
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
		return a, tea.Batch(
			tickCmd(a.cfg.RefreshInterval),
			fetchStatuses(a.controller, a.services),
		)

	case statusBatchMsg:
		for k, v := range m.statuses {
			a.statuses[k] = v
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
	if a.mode == ModeMain {
		switch msg.String() {
		case "q", "ctrl+c":
			return a, tea.Quit
		case "j", "down":
			for i := a.selected + 1; i < len(a.services); i++ {
				if a.isVisible(i) {
					a.selected = i
					break
				}
			}
			return a, a.fetchMetricsAndPreview()
		case "k", "up":
			for i := a.selected - 1; i >= 0; i-- {
				if a.isVisible(i) {
					a.selected = i
					break
				}
			}
			return a, a.fetchMetricsAndPreview()
		case "S":
			return a, a.cmdStart()
		case "s":
			return a, a.cmdStop()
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
		case "H":
			a.showUnregistered = !a.showUnregistered
			a.clampSelectionToVisible()
			return a, a.fetchMetricsAndPreview()
		case "?":
			a.mode = ModeHelp
			return a, nil
		}
	}
	return a, nil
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
		if err := a.controller.Start(s.PlistPath); err != nil {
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
		if err := a.controller.Stop(s.Label); err != nil {
			return toastMsg{text: "stop: " + err.Error(), err: true}
		}
		return toastMsg{text: "stopped " + s.Display}
	}
}

func (a *App) cmdRestart() tea.Cmd {
	s := a.current()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		if err := a.controller.Restart(s.Label); err != nil {
			return toastMsg{text: "restart: " + err.Error(), err: true}
		}
		return toastMsg{text: "restarted " + s.Display}
	}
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
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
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

func (a *App) View() string {
	if a.mode == ModeHelp {
		return a.renderHelp()
	}
	if a.mode == ModeLogs {
		return a.renderLogs()
	}
	if a.mode == ModeConfirm {
		return styleApp.Render("Config changed. Restart service now? [y/N]")
	}
	if len(a.services) == 0 {
		return styleApp.Render("No services found. Drop a *.plist into ~/Library/LaunchAgents, or check exclude_prefixes in svcctl config.")
	}

	left := a.renderList()
	right := a.renderDetail()
	body := lipglossJoin(left, right)

	bar := a.renderStatusBar()
	if a.toast != "" {
		style := styleToastOK
		if a.toastErr {
			style = styleToastErr
		}
		bar = style.Render(a.toast) + "  " + bar
	}

	return styleApp.Render(fmt.Sprintf("%s\n%s", body, bar))
}

func lipglossJoin(a, b string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, a, " ", b)
}
