package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/discover"
	"svcctl/internal/logtail"
)

func (a *App) enterLogs() tea.Cmd {
	s := a.current()
	if s == nil {
		return func() tea.Msg { return toastMsg{text: "no service selected", err: true} }
	}
	if a.logSource == "" {
		a.logSource = "stderr"
	}
	path := a.logPath(s, a.logSource)
	if path == "" {
		return func() tea.Msg { return toastMsg{text: "no log path", err: true} }
	}

	if a.logCancel != nil {
		a.logCancel()
	}
	a.logBuf = nil
	a.mode = ModeLogs

	ctx, cancel := context.WithCancel(context.Background())
	a.logCtx = ctx
	a.logCancel = cancel

	ch, err := logtail.Start(ctx, path, 200)
	if err != nil {
		return func() tea.Msg { return toastMsg{text: "tail: " + err.Error(), err: true} }
	}
	a.logCh = ch
	return readLogLine(s.Label, ch)
}

func (a *App) exitLogs() {
	if a.logCancel != nil {
		a.logCancel()
		a.logCancel = nil
	}
	a.logCh = nil
	a.mode = ModeMain
	a.logBuf = nil
}

func (a *App) logPath(s *discover.Service, source string) string {
	if s == nil {
		return ""
	}
	if source == "stdout" {
		return s.StdoutLog
	}
	return s.StderrLog
}

// readLogLine returns a tea.Cmd that reads ONE line from ch and emits logLineMsg.
// We chain reads in Update so the channel stays drained.
func readLogLine(label string, ch <-chan string) tea.Cmd {
	return func() tea.Msg {
		line, ok := <-ch
		if !ok {
			return logStreamClosedMsg{label: label}
		}
		return logLineMsg{label: label, line: line}
	}
}

func (a *App) renderLogs() string {
	s := a.current()
	title := a.tr("日志", "Logs")
	if s != nil {
		title = s.Display + " — " + a.logSource + ".log"
	}
	body := strings.Join(a.logBuf, "\n")
	hint := styleStatusBar.Render(a.tr("[f] 切换标准输出/错误日志   [q/Esc] 返回", "[f] toggle stdout/stderr   [q/Esc] back"))
	return a.renderFrame(title + "\n\n" + body + "\n" + hint)
}

type logState struct {
	// per-service ctx for log streaming
	logCtx    context.Context
	logCancel context.CancelFunc
	logBuf    []string
	logCap    int
	logSource string // "stdout" or "stderr"
	logCh     <-chan string
}

type logMessage interface{ applyLog(*App) tea.Cmd }
type logLineMsg struct {
	label string
	line  string
}

type logStreamClosedMsg struct {
	label string
}

func (m logLineMsg) applyLog(a *App) tea.Cmd {
	a.logBuf = append(a.logBuf, m.line)
	if len(a.logBuf) > a.logCap {
		a.logBuf = a.logBuf[len(a.logBuf)-a.logCap:]
	}
	return readLogLine(m.label, a.logCh)

}
func (m logStreamClosedMsg) applyLog(a *App) tea.Cmd { return nil }
func (a *App) handleLogsKey(m tea.KeyMsg) tea.Cmd {
	switch m.String() {
	case "q", "esc":
		a.exitLogs()
		return nil
	case "f":
		if a.logSource == "stderr" {
			a.logSource = "stdout"
		} else {
			a.logSource = "stderr"
		}
		return a.enterLogs()
	}
	return nil

}
