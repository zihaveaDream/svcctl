package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/logtail"
)

func (a *App) enterLogs() tea.Cmd {
	s := a.current()
	if s == nil {
		return func() tea.Msg { return toastMsg{text: "no service selected", err: true} }
	}
	if s.StderrLog == "" && s.StdoutLog == "" {
		return func() tea.Msg { return toastMsg{text: "no log path", err: true} }
	}
	a.exitLogs()
	a.mode = ModeLogs
	a.logDisplay, a.logKey = s.Display, serviceKey(s)
	a.logStdout, a.logStderr = s.StdoutLog, s.StderrLog
	if s.StderrLog == "" {
		return a.openLog("stdout", false)
	}
	return a.openLog("stderr", true)
}

func (a *App) exitLogs() {
	if a.pendingLog != nil {
		a.pendingLog.cancel()
	}
	if a.activeLog != nil {
		a.activeLog.cancel()
	}
	a.pendingLog, a.activeLog = nil, nil
	a.logErr, a.logKey, a.logDisplay, a.logSource = "", "", "", ""
	a.logStderr, a.logStdout = "", ""
	a.clearLogBuffer()
	if a.mode == ModeLogs {
		a.mode = ModeMain
	}
}

const logByteLimit = 4 << 20

type logState struct {
	logWorkers                    *logWorkers
	logSequence, logRead          uint64
	activeLog, pendingLog         *logSession
	logDisplay, logKey, logSource string
	logStderr, logStdout, logErr  string
	logBuf                        []string
	logCap, logBytes, logDropped  int
	logPaused                     bool
	logOffset, logNew             int
}

func (a *App) clearLogBuffer() {
	a.logBuf = nil
	a.logBytes, a.logDropped = 0, 0
	a.logPaused = false
	a.logOffset, a.logNew = 0, 0
}

func (a *App) appendLog(line string) {
	a.logBuf = append(a.logBuf, line)
	a.logBytes += len(line)
	if a.logPaused {
		a.logNew++
	}
	for len(a.logBuf) > a.logCap || a.logBytes > logByteLimit {
		a.logBytes -= len(a.logBuf[0])
		a.logBuf[0] = ""
		a.logBuf = a.logBuf[1:]
		a.logDropped++
		a.logOffset = max(0, a.logOffset-1)
	}
}

func (a *App) logBodyHeight() int {
	h := a.height
	if h <= 0 {
		h = 24
	}
	if a.logErr != "" {
		h--
	}
	return max(1, h-styleApp.GetVerticalFrameSize()-3)
}

func (a *App) logStart() int {
	last := max(0, len(a.logBuf)-a.logBodyHeight())
	if a.logPaused {
		return min(a.logOffset, last)
	}
	return last
}

func (a *App) handleLogsKey(m tea.KeyMsg) tea.Cmd {
	offset := a.logStart()
	switch m.String() {
	case "q", "esc":
		a.exitLogs()
		return nil
	case "ctrl+c":
		a.exitLogs()
		return tea.Quit
	case "f":
		source := a.logSource
		if a.pendingLog != nil {
			source = a.pendingLog.source
		}
		if source == "stderr" {
			return a.openLog("stdout", false)
		}
		return a.openLog("stderr", false)
	case "j", "down":
		offset++
	case "k", "up":
		offset--
	case "pgdown":
		offset += a.logBodyHeight()
	case "pgup":
		offset -= a.logBodyHeight()
	case "home":
		offset = 0
	case "end":
		offset = len(a.logBuf)
	default:
		return nil
	}
	last := max(0, len(a.logBuf)-a.logBodyHeight())
	a.logOffset = min(max(0, offset), last)
	a.logPaused = a.logOffset < last
	if !a.logPaused {
		a.logNew = 0
	}
	return nil
}

func (a *App) renderLogs() string {
	width := a.width - styleApp.GetHorizontalFrameSize()
	if a.width <= 0 {
		width = 80
	}
	width = max(1, width)
	source := a.logSource
	if source == "" && a.pendingLog != nil {
		source = a.pendingLog.source
	}
	title := source + " · " + cleanProxyText(a.logDisplay) + " · " + cleanProxyText(a.logKey)
	status := a.tr("跟随", "Live")
	if a.activeLog == nil {
		status = a.tr("未跟随", "Stopped")
	}
	if a.logPaused {
		status = fmt.Sprintf(a.tr("回看 +%d", "Paused +%d"), a.logNew)
	}
	if a.logDropped > 0 {
		status += fmt.Sprintf(a.tr(" · 已淘汰 %d 行", " · dropped %d"), a.logDropped)
	}
	if a.pendingLog != nil {
		status += " · " + a.tr("正在打开 ", "Opening ") + a.pendingLog.source
	}
	lines := []string{truncate(title, width), truncate(status, width)}
	if a.logErr != "" {
		lines = append(lines, truncate(cleanProxyText(a.logErr), width))
	}
	start := a.logStart()
	for _, raw := range a.logBuf[start:min(len(a.logBuf), start+a.logBodyHeight())] {
		line := cleanProxyText(raw)
		if strings.HasSuffix(line, logtail.TruncatedSuffix) {
			line = a.tr("[已截断] ", "[truncated] ") + strings.TrimSuffix(line, logtail.TruncatedSuffix)
		}
		lines = append(lines, truncate(line, width))
	}
	for len(lines) < a.height-styleApp.GetVerticalFrameSize()-1 {
		lines = append(lines, "")
	}
	hint := a.tr("f 切源  q/Esc 返回  j/k 翻行  PgUp/PgDn 翻页  Home/End 首尾", "f switch  q/Esc back  j/k scroll  PgUp/PgDn page  Home/End top/bottom")
	if width < 60 {
		hint = "f  q/Esc  j/k  Home/End"
	}
	lines = append(lines, styleStatusBar.Render(truncate(hint, width-styleStatusBar.GetHorizontalFrameSize())))
	return a.renderFrame(strings.Join(lines, "\n"))
}
