package ui

import (
	"fmt"
	"strings"
)

func (a *App) renderPower() string {
	var b strings.Builder
	fmt.Fprintf(&b, "耗电诊断\n")
	fmt.Fprintf(&b, "r 刷新  q/esc 返回\n\n")

	if a.powerErr != "" {
		fmt.Fprintf(&b, "错误: %s\n", a.powerErr)
		return a.renderFrame(b.String())
	}
	if a.powerSnapshot == nil {
		fmt.Fprintf(&b, "正在读取 pmset 快照...\n")
		return a.renderFrame(b.String())
	}

	fmt.Fprintf(&b, "人类可读结论\n")
	for i, item := range a.powerSnapshot.Items {
		if i >= 8 {
			fmt.Fprintf(&b, "  ... 还有 %d 条结论未在当前视图展示\n", len(a.powerSnapshot.Items)-i)
			break
		}
		fmt.Fprintf(&b, "  [%s] %s\n", item.Severity, item.Title)
		if item.Human != "" {
			fmt.Fprintf(&b, "       %s\n", wrapIndented(item.Human, viewWidth(a.width)-9, "       "))
		}
		if item.Raw != "" {
			fmt.Fprintf(&b, "       原文: %s\n", truncate(item.Raw, viewWidth(a.width)-13))
		}
	}

	fmt.Fprintf(&b, "\n原始输出: pmset -g assertions\n")
	for _, line := range limitLines(a.powerSnapshot.RawAssertions, rawLineBudget(a.height)) {
		fmt.Fprintf(&b, "  %s\n", truncate(line, viewWidth(a.width)-4))
	}
	if strings.TrimSpace(a.powerSnapshot.RawSchedule) != "" {
		fmt.Fprintf(&b, "\n原始输出: pmset -g sched\n")
		for _, line := range limitLines(a.powerSnapshot.RawSchedule, 8) {
			fmt.Fprintf(&b, "  %s\n", truncate(line, viewWidth(a.width)-4))
		}
	}
	if strings.TrimSpace(a.powerSnapshot.RawSettings) != "" {
		fmt.Fprintf(&b, "\n原始输出: pmset -g custom\n")
		for _, line := range limitLines(a.powerSnapshot.RawSettings, 12) {
			fmt.Fprintf(&b, "  %s\n", truncate(line, viewWidth(a.width)-4))
		}
	}
	return a.renderFrame(b.String())
}

func limitLines(s string, max int) []string {
	if max <= 0 {
		max = 20
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > max {
		return append(lines[:max], fmt.Sprintf("... 还有 %d 行原文未展示", len(lines)-max))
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
