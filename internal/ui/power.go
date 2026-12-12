package ui

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"svcctl/internal/power"
)

// A link is a rendered line index, recalculated after resize or translation.
// Keep source line numbers distinct from the severity-sorted finding order.
type powerLine struct {
	text string
	link int
}

func (a *App) powerSize() (int, int) {
	width, height := a.width, a.height
	if width <= 0 {
		width = 100
	}
	if height <= 0 {
		height = 24
	}
	return max(1, width-styleApp.GetHorizontalFrameSize()), max(1, height-styleApp.GetVerticalFrameSize()-2)
}

func (a *App) powerLines(width int) []powerLine {
	var lines []powerLine
	add := func(text string) {
		text = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, ansi.Strip(text))
		for _, line := range strings.Split(ansi.Hardwrap(text, max(1, width-2), true), "\n") {
			lines = append(lines, powerLine{text: line, link: -1})
		}
	}
	if a.powerErr != "" {
		add(a.tr("错误", "Error") + " · " + a.powerErr)
	}
	s := a.powerSnapshot
	if s == nil {
		if len(lines) == 0 {
			add(a.tr("正在读取 pmset 快照…", "Reading pmset snapshot…"))
		}
		return lines
	}
	type span struct{ start, end int }
	findings := make(map[int]span, len(s.Items))
	for _, item := range s.Items {
		start := len(lines)
		add(fmt.Sprintf("[%s] %s", a.powerSeverity(item.Severity), a.tr(item.Title, item.TitleEN)))
		if human := a.tr(item.Human, item.HumanEN); human != "" {
			add(human)
		}
		if item.RawLine > 0 {
			findings[item.RawLine] = span{start, len(lines)}
		}
	}
	for _, part := range []struct {
		name, raw string
		err       error
	}{
		{"assertions", s.RawAssertions, nil},
		{"sched", s.RawSchedule, s.ScheduleErr},
		{"custom", s.RawSettings, s.SettingsErr},
	} {
		if part.err != nil {
			add(a.tr("查询失败", "Query failed") + " · " + part.err.Error())
		}
		if strings.TrimSpace(part.raw) == "" {
			continue
		}
		add(a.tr("原文", "Raw") + " · pmset -g " + part.name)
		for i, raw := range strings.Split(strings.TrimRight(part.raw, "\n"), "\n") {
			start := len(lines)
			add(raw)
			if f, ok := findings[i+1]; ok && part.name == "assertions" {
				for j := f.start; j < f.end; j++ {
					lines[j].link = start
				}
				for j := start; j < len(lines); j++ {
					lines[j].link = f.start
				}
			}
		}
	}
	if len(lines) == 0 {
		add(a.tr("无法判断断言状态", "Unknown assertion state"))
	}
	return lines
}

func (a *App) renderPower() string {
	width, height := a.powerSize()
	lines := a.powerLines(width)
	cursor := min(max(0, a.powerCursor), len(lines)-1)
	start := min(cursor, max(0, len(lines)-height))
	end := min(start+height, len(lines))
	title := a.tr("耗电诊断", "Power diagnostics")
	if a.powerCancel != nil {
		title += a.tr(" · 刷新中", " · refreshing")
	}
	title += fmt.Sprintf(" %d/%d", cursor+1, len(lines))
	var body []string
	for i := start; i < end; i++ {
		prefix := "  "
		if i == cursor {
			prefix = "› "
		}
		body = append(body, truncate(prefix+lines[i].text, width))
	}
	content := lipgloss.NewStyle().Height(height).Render(strings.Join(body, "\n"))
	hint := a.tr("q/Esc 返回  r 刷新  Enter 原文/结论  j/k 滚动  PgUp/PgDn 翻页  Home/End 首尾", "q/Esc back  r refresh  Enter raw/finding  j/k scroll  PgUp/PgDn  Home/End")
	if width < 60 {
		hint = a.tr("q 返回 r 刷新 Enter 原文 j/k", "q back r refresh Enter raw j/k")
	}
	return a.renderFrame(truncate(title, width) + "\n" + content + "\n" + truncate(hint, width))
}

func (a *App) powerSeverity(severity power.Severity) string {
	switch severity {
	case power.SeverityHigh:
		return a.tr("高", "High")
	case power.SeverityMedium:
		return a.tr("中", "Medium")
	default:
		return a.tr("信息", "Info")
	}
}

type powerState struct {
	powerSnapshot *power.Snapshot
	powerErr      string
	powerCursor   int
	powerRunID    uint64
	powerCancel   context.CancelFunc
	powerPending  bool
	capturePower  func(context.Context) (*power.Snapshot, error)
}

type powerSnapshotMsg struct {
	runID    uint64
	snapshot *power.Snapshot
	err      error
}

func (a *App) fetchPowerSnapshot() tea.Cmd {
	if a.powerCancel != nil {
		a.powerPending = true
		return nil
	}
	a.powerRunID++
	id := a.powerRunID
	capture := a.capturePower
	if capture == nil {
		capture = power.CaptureContext
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.powerCancel = cancel
	return a.jobs.command(func() tea.Msg {
		defer cancel()
		snapshot, err := capture(ctx)
		return powerSnapshotMsg{runID: id, snapshot: snapshot, err: err}
	})
}

func (a *App) acceptPower(m powerSnapshotMsg) tea.Cmd {
	if a.mode != ModePower || m.runID != a.powerRunID || a.powerCancel == nil {
		return nil
	}
	a.powerCancel()
	a.powerCancel = nil
	a.powerSnapshot = m.snapshot
	a.powerCursor = 0
	a.powerErr = ""
	if m.err != nil {
		a.powerErr = m.err.Error()
	}
	if a.powerPending {
		a.powerPending = false
		return a.fetchPowerSnapshot()
	}
	return nil
}

func (a *App) cancelPower() {
	if a.powerCancel != nil {
		a.powerCancel()
	}
	a.powerState = powerState{powerRunID: a.powerRunID + 1, capturePower: a.capturePower}
}

func (a *App) handlePowerKey(m tea.KeyMsg) tea.Cmd {
	switch m.String() {
	case "ctrl+c":
		a.cancelPower()
		return tea.Quit
	case "q", "esc":
		a.cancelPower()
		a.mode = ModeMain
		return nil
	case "r":
		return a.fetchPowerSnapshot()
	}
	width, height := a.powerSize()
	lines := a.powerLines(width)
	cursor := min(max(0, a.powerCursor), len(lines)-1)
	switch m.String() {
	case "j", "down":
		cursor++
	case "k", "up":
		cursor--
	case "home":
		cursor = 0
	case "end":
		cursor = len(lines) - 1
	case "pgup":
		cursor -= height
	case "pgdown":
		cursor += height
	case "enter":
		if lines[cursor].link >= 0 {
			cursor = lines[cursor].link
		}
	}
	a.powerCursor = min(max(0, cursor), len(lines)-1)
	return nil
}
