package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/launchd"
	"svcctl/internal/probe"
)

func (a *App) renderDetail(height int) string {
	_, detailWidth := a.panelWidths()
	if len(a.services) == 0 {
		return fixedPanelStyle(styleDetailBox, height).Width(detailWidth).Render(a.tr("（无服务）", "(no service)"))
	}
	s := a.services[a.selected]
	st := a.statuses[s.Label]
	textWidth := detailTextWidth(detailWidth)
	valueWidth := detailValueWidth(detailWidth)

	var b strings.Builder
	field := func(zh, en, value string) {
		fmt.Fprintf(&b, "%s%s\n", fitText(a.tr(zh, en)+":", 13), truncate(value, valueWidth))
	}
	wrappedField := func(zh, en, value string) {
		fmt.Fprintf(&b, "%s%s\n", fitText(a.tr(zh, en)+":", 13), wrapIndented(value, valueWidth, "             "))
	}
	fmt.Fprintf(&b, "%s\n", lipgloss.NewStyle().Bold(true).Render(truncate(s.Display, textWidth)))
	field("模式", "Mode", styleModeInline.Render(a.keyModeLabel()))
	wrappedField("模式按键", "Mode keys", a.modeGuideText())
	if a.serviceOperation != nil && a.serviceOperation.key == serviceKey(s) {
		field("当前操作", "Operation", styleModeInline.Render(a.serviceOperation.status))
	}
	if s.Description != "" {
		wrappedField("说明", "About", s.Description)
	}
	field("标识", "Label", s.Label)
	field("作用域", "Domain", fmt.Sprint(s.Target.WithDefaultLabel(s.Label).Domain))
	if st != nil {
		field("状态", "State", a.stateText(st.State))
		field("已启用", "Enabled", a.tr(map[bool]string{true: "是", false: "否"}[st.Enabled], fmt.Sprint(st.Enabled)))
		if st.PID > 0 {
			field("PID", "PID", fmt.Sprint(st.PID))
		}
		if st.LastExitCode != 0 {
			field("退出码", "LastExit", fmt.Sprint(st.LastExitCode))
		}
	} else {
		field("状态", "State", a.stateText(launchd.StateUnknown))
	}
	if len(s.Ports) > 0 {
		field("配置端口", "Cfg Ports", fmt.Sprint(s.Ports))
	}
	if ports, ok := a.portsByLabel[s.Label]; ok {
		field("监听端口", "Live Ports", fmt.Sprint(ports))
	}
	if r := a.lastProxy[serviceKey(s)]; r != nil {
		field("代理", "Proxy", probe.MaskProxy(r.Proxy))
		field("出口 IP", "Exit IP", a.renderProxyIP(r.IP))
		field("Google", "Google", a.renderProxyCheck(r.Google))
	}
	if s.ConfigPath != "" {
		field("配置路径", "ConfigPath", s.ConfigPath)
	}
	if s.StdoutLog != "" {
		field("标准输出", "StdoutLog", s.StdoutLog)
	}
	if s.StderrLog != "" {
		field("错误日志", "StderrLog", s.StderrLog)
	}
	if s.PlistPath != "" {
		field("Plist", "Plist", s.PlistPath)
	}
	if pm, ok := a.metricsByLabel[s.Label]; ok && pm != nil && pm.Etime != "" {
		field("运行时长", "Uptime", pm.Etime)
		field("CPU", "CPU", fmt.Sprintf("%.1f%%", pm.CPUPercent))
		field("内存", "RSS", humanBytes(pm.RSSBytes))
	}
	if preview, ok := a.previewByLabel[s.Label]; ok && len(preview) > 0 {
		fmt.Fprintf(&b, "\n%s\n", a.tr("最近日志:", "Recent log:"))
		for _, line := range preview {
			fmt.Fprintf(&b, "  %s\n", truncate(line, textWidth-2))
		}
	}

	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	lines = fitPanelLines(lines, fixedPanelContentHeight(styleDetailBox, height))
	return fixedPanelStyle(styleDetailBox, height).Width(detailWidth).Render(strings.Join(lines, "\n"))
}

func (a *App) stateText(state launchd.State) string {
	zh := map[launchd.State]string{
		launchd.StateRunning: "运行中", launchd.StateStopped: "已停止",
		launchd.StateCrashed: "异常退出", launchd.StateInvalid: "无效", launchd.StateUnknown: "未知",
	}[state]
	if zh == "" {
		return state.String()
	}
	return a.tr(zh, state.String())
}

func detailTextWidth(panelWidth int) int {
	width := panelWidth - styleDetailBox.GetHorizontalPadding()
	if width < 1 {
		return panelWidth
	}
	return width
}

func detailValueWidth(panelWidth int) int {
	const labelWidth = 13
	width := detailTextWidth(panelWidth) - labelWidth
	if width < 8 {
		return 8
	}
	return width
}

func humanBytes(n int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	switch {
	case n >= GB:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(GB))
	case n >= MB:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(MB))
	case n >= KB:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(KB))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// renderStatusBar renders the bottom key hints.
func (a *App) renderStatusBar(width int) string {
	return a.renderStatusBarContent(width)
}

type keyHint struct {
	Key    string
	Action string
}

func renderKeyHints(keys []keyHint, width int) string {
	return wrapKeyHints(keys, width)
}
