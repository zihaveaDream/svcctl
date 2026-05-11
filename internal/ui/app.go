package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
)

type Mode int

const (
	ModeMain Mode = iota
	ModeLogs
	ModeConfirm
	ModeHelp
)

type App struct {
	cfg        *config.Config
	cfgPath    string
	controller launchd.Controller
	services   []*discover.Service
	selected   int
	mode       Mode

	statuses map[string]*launchd.Status

	toast      string
	toastErr   bool
	toastUntil time.Time

	width, height int

	// per-service ctx for log streaming
	logCtx    context.Context
	logCancel context.CancelFunc
}

func NewApp(cfg *config.Config, cfgPath string, controller launchd.Controller, services []*discover.Service) *App {
	return &App{
		cfg:        cfg,
		cfgPath:    cfgPath,
		controller: controller,
		services:   services,
		statuses:   map[string]*launchd.Status{},
	}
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
	}

	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if a.mode == ModeMain {
		switch msg.String() {
		case "q", "ctrl+c":
			return a, tea.Quit
		case "j", "down":
			if a.selected < len(a.services)-1 {
				a.selected++
			}
			return a, nil
		case "k", "up":
			if a.selected > 0 {
				a.selected--
			}
			return a, nil
		}
	}
	return a, nil
}

func (a *App) View() string {
	if len(a.services) == 0 {
		return styleApp.Render("No services found. Drop a com.r3d.*.plist into ~/Library/LaunchAgents.")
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

// lipglossJoin is a helper kept simple to avoid importing lipgloss.JoinHorizontal in this stub.
func lipglossJoin(a, b string) string {
	// Real implementation in list.go/detail.go will replace this stub.
	return a + "\n" + b
}

func (a *App) renderList() string      { return "list-stub" }
func (a *App) renderDetail() string    { return "detail-stub" }
func (a *App) renderStatusBar() string { return "bar-stub" }
