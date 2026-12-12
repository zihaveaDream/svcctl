package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"strings"

	"svcctl/internal/power"
)

func (a *App) renderPower() string {
	var b strings.Builder
	fmt.Fprintln(&b, a.tr("耗电诊断", "Power diagnostics"))
	fmt.Fprintln(&b, a.tr("[r] 刷新  [q/Esc] 返回", "[r] refresh  [q/Esc] back"))
	fmt.Fprintln(&b)

	if a.powerErr != "" {
		fmt.Fprintf(&b, "%s: %s\n", a.tr("错误", "Error"), a.powerErr)
		return a.renderFrame(b.String())
	}
	if a.powerSnapshot == nil {
		fmt.Fprintln(&b, a.tr("正在读取 pmset 快照...", "Reading pmset snapshot..."))
		return a.renderFrame(b.String())
	}

	fmt.Fprintln(&b, a.tr("诊断结论", "Findings"))
	for i, item := range a.powerSnapshot.Items {
		if i >= 8 {
			fmt.Fprintf(&b, a.tr("  ... 还有 %d 条结论未在当前视图展示\n", "  ... %d more findings not shown\n"), len(a.powerSnapshot.Items)-i)
			break
		}
		title, human := a.tr(item.Title, item.TitleEN), a.tr(item.Human, item.HumanEN)
		fmt.Fprintf(&b, "  [%s] %s\n", a.powerSeverity(item.Severity), title)
		if human != "" {
			fmt.Fprintf(&b, "       %s\n", wrapIndented(human, viewWidth(a.width)-9, "       "))
		}
		if item.Raw != "" {
			fmt.Fprintf(&b, "       %s: %s\n", a.tr("原文", "Raw"), truncate(item.Raw, viewWidth(a.width)-13))
		}
	}

	fmt.Fprintf(&b, "\n%s: pmset -g assertions\n", a.tr("原始输出", "Raw output"))
	for _, line := range a.limitPowerLines(a.powerSnapshot.RawAssertions, rawLineBudget(a.height)) {
		fmt.Fprintf(&b, "  %s\n", truncate(line, viewWidth(a.width)-4))
	}
	if strings.TrimSpace(a.powerSnapshot.RawSchedule) != "" {
		fmt.Fprintf(&b, "\n%s: pmset -g sched\n", a.tr("原始输出", "Raw output"))
		for _, line := range a.limitPowerLines(a.powerSnapshot.RawSchedule, 8) {
			fmt.Fprintf(&b, "  %s\n", truncate(line, viewWidth(a.width)-4))
		}
	}
	if strings.TrimSpace(a.powerSnapshot.RawSettings) != "" {
		fmt.Fprintf(&b, "\n%s: pmset -g custom\n", a.tr("原始输出", "Raw output"))
		for _, line := range a.limitPowerLines(a.powerSnapshot.RawSettings, 12) {
			fmt.Fprintf(&b, "  %s\n", truncate(line, viewWidth(a.width)-4))
		}
	}
	return a.renderFrame(b.String())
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

func (a *App) limitPowerLines(s string, max int) []string {
	if max <= 0 {
		max = 20
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > max {
		return append(lines[:max], fmt.Sprintf(a.tr("... 还有 %d 行原文未展示", "... %d more raw lines not shown"), len(lines)-max))
	}
	return lines
}

func rawLineBudget(height int) int {
	if height <= 0 {
		return 24
	}
	if height < 20 {
		return 8
	}
	return height / 2
}

func viewWidth(width int) int {
	if width <= 0 {
		return 100
	}
	if width < 60 {
		return 60
	}
	return width - 4
}

type powerState struct {
	powerSnapshot *power.Snapshot
	powerErr      string
}
type powerSnapshotMsg struct {
	snapshot *power.Snapshot
	err      error
}

func (a *App) fetchPowerSnapshot() tea.Cmd {
	return func() tea.Msg {
		snapshot, err := power.Capture()
		return powerSnapshotMsg{snapshot: snapshot, err: err}
	}
}

func (a *App) acceptPower(m powerSnapshotMsg) tea.Cmd {

	if m.err != nil {
		a.powerErr = m.err.Error()
		return nil
	}
	a.powerErr = ""
	a.powerSnapshot = m.snapshot
	return nil

}
func (a *App) handlePowerKey(m tea.KeyMsg) tea.Cmd {
	switch m.String() {
	case "q", "esc":
		a.mode = ModeMain
		return nil
	case "r":
		return a.fetchPowerSnapshot()
	}
	return nil

}
