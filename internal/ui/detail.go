package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
)

func (a *App) renderDetail(height int) string {
	_, detailWidth := a.panelWidths()
	s := a.current()
	if s == nil {
		lines := a.emptyLines()
		for i, line := range lines {
			lines[i] = truncate(line, detailTextWidth(detailWidth))
		}
		lines = fitPanelLines(lines, fixedPanelContentHeight(styleDetailBox, height))
		return fixedPanelStyle(styleDetailBox, height).Width(detailWidth).Render(strings.Join(lines, "\n"))
	}

	st := a.statuses[serviceKey(s)]
	textWidth := detailTextWidth(detailWidth)
	valueWidth := detailValueWidth(detailWidth)

	var b strings.Builder
	field := func(zh, en, value string) {
		fmt.Fprintf(&b, "%s%s\n", fitText(a.tr(zh, en)+":", 13), truncate(value, valueWidth))
	}
	line := func(text string) {
		fmt.Fprintln(&b, truncate(cleanProxyText(text), textWidth))
	}
	fmt.Fprintln(&b, lipgloss.NewStyle().Bold(true).Render(truncate(cleanProxyText(s.Display), textWidth)))
	for _, part := range wrapListHint(cleanProxyText(serviceKey(s)), textWidth, 2) {
		line(part)
	}
	line(a.statusSummary(s))
	if a.serviceOperation != nil && a.serviceOperation.key == serviceKey(s) {
		field("当前操作", "Operation", styleModeInline.Render(cleanProxyText(a.serviceOperation.status)))
	}
	for _, problem := range a.serviceIssues(s) {
		line(problem)
	}
	for _, summary := range a.recoveryLines(s) {
		line(summary)
	}
	if st != nil {
		if st.PID > 0 {
			field("PID", "PID", fmt.Sprint(st.PID))
		}
		if st.ExitKnown || st.LastExitCode != 0 {
			field("退出码", "LastExit", fmt.Sprint(st.LastExitCode))
		}
	}
	field("模式", "Mode", styleModeInline.Render(a.keyModeLabel()))
	if pm := a.metricsByKey[serviceKey(s)]; pm != nil && pm.Etime != "" {
		field("运行时长", "Uptime", cleanProxyText(pm.Etime))
		field("CPU", "CPU", fmt.Sprintf("%.1f%%", pm.CPUPercent))
		field("内存", "RSS", humanBytes(pm.RSSBytes))
	} else if st != nil && st.PID > 0 {
		field("进程指标", "Metrics", a.tr("暂无数据", "unavailable"))
	}
	if len(s.Ports) > 0 {
		field("配置端口", "Cfg Ports", fmt.Sprint(s.Ports))
	}
	if ports, ok := a.portsByKey[serviceKey(s)]; ok {
		field("监听端口", "Live Ports", fmt.Sprint(ports))
	}
	if r := a.lastProxy[serviceKey(s)]; r != nil {
		field("代理", "Proxy", probe.MaskProxy(r.Proxy))
		field("出口 IP", "Exit IP", a.renderProxyIP(r.IP))
		field("Google", "Google", a.renderProxyCheck(r.Google))
	}
	if s.ConfigPath != "" {
		field("配置路径", "ConfigPath", cleanProxyText(s.ConfigPath))
	}
	if s.StdoutLog != "" {
		field("标准输出", "StdoutLog", cleanProxyText(s.StdoutLog))
	}
	if s.StderrLog != "" {
		field("错误日志", "StderrLog", cleanProxyText(s.StderrLog))
	}
	if s.PlistPath != "" {
		field("Plist", "Plist", cleanProxyText(s.PlistPath))
	}
	if description := s.DescriptionFor(a.cfg.Language); description != "" {
		for _, part := range wrapListHint(cleanProxyText(description), textWidth, 2) {
			line(part)
		}
	}
	if preview, ok := a.previewByKey[serviceKey(s)]; ok && len(preview) > 0 {
		fmt.Fprintf(&b, "\n%s\n", a.tr("最近日志:", "Recent log:"))
		for _, entry := range preview {
			line("  " + entry)
		}
	}

	for _, part := range wrapListHint(a.modeGuideText(), textWidth, 3) {
		line(part)
	}
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	if limit := fixedPanelContentHeight(styleDetailBox, height); limit > 0 && len(lines) > limit {
		lines = lines[:limit]
		if limit > 3 {
			lines[limit-1] = truncate(a.tr("… ? 查看完整信息", "… ? for details"), textWidth)
		}
	}
	return fixedPanelStyle(styleDetailBox, height).Width(detailWidth).Render(strings.Join(lines, "\n"))
}

func (a *App) statusSummary(s *discover.Service) string {
	st := a.statuses[serviceKey(s)]
	state := launchd.StateUnknown
	enabled := a.tr("启用状态未知", "enabled unknown")
	if st != nil {
		state = st.State
		if st.EnabledKnown {
			enabled = a.tr("已禁用", "disabled")
			if st.Enabled {
				enabled = a.tr("已启用", "enabled")
			}
		}
	}
	text := a.stateText(state)
	if st != nil && st.Loaded && state == launchd.StateStopped {
		if st.ExitKnown {
			text = a.tr("已退出", "exited")
		} else {
			text = a.tr("等待触发", "waiting")
		}
	}
	return text + " · " + enabled
}

func (a *App) emptyReason() string {
	if len(a.services) == 0 {
		return a.tr("未扫描到服务", "No services found")
	}
	return a.tr("当前筛选下没有服务", "No matching services")
}

func (a *App) emptyLines() []string {
	lines := []string{a.emptyReason()}
	if a.filter != "" {
		lines = append(lines, a.tr("JUMP / Enter 清除筛选", "JUMP / Enter clears filter"))
	}
	if len(a.services) > 0 && !a.showUnregistered {
		lines = append(lines, a.tr("NORMAL H 显示未登记服务", "NORMAL H shows unregistered"))
	}
	lines = append(lines, a.tr("CONTROL E 编辑配置 · ? 帮助", "CONTROL E edit config · ? help"))
	if len(a.cfg.Warnings) > 0 {
		lines = append(lines, cleanProxyText(a.cfg.Warnings[0]), a.tr("? End 查看扫描诊断", "? End for scan diagnostics"))
	}
	return lines
}

func (a *App) serviceIssues(s *discover.Service) []string {
	var out []string
	switch {
	case len(s.Sources) > 1:
		out = append(out, a.tr("来源冲突，操作已暂停 · ? End", "Source conflict · ? End"))
		out = append(out, s.Sources...)
	case s.LoadError != "":
		out = append(out, a.tr("加载失败", "Load failed")+" · "+s.LoadError)
	case s.Missing:
		out = append(out, a.tr("缺少 plist，操作已暂停", "Missing plist. Actions blocked."))
	}
	if s.Ambiguous {
		out = append(out, a.tr("跨域重名，暂缓配置覆盖", "Multiple domains. Overrides ignored."))
	} else if s.Warning != "" {
		out = append(out, s.Warning)
	}
	if st := a.statuses[serviceKey(s)]; st != nil {
		for _, err := range []error{st.StatusErr, st.EnabledErr} {
			if err != nil {
				out = append(out, err.Error())
			}
		}
	}
	if a.lastChangeKey == serviceKey(s) && a.lastChange.err != nil {
		out = append(out, a.lastChange.message(a.cfg.Language).text)
	}
	if a.uncertain[serviceKey(s)] {
		out = append(out, a.tr("变更结果待核验", "Change awaiting verification"))
	}
	return out
}

func (a *App) recoveryLines(s *discover.Service) []string {
	if a.summary.key != serviceKey(s) || a.summary.version != a.configVersion {
		return nil
	}
	var out []string
	if a.summary.err != nil {
		out = append(out, a.tr("恢复点读取失败", "Restore read failed")+" · "+a.summary.err.Error())
	}
	for _, r := range a.summary.records {
		state := a.tr("已停止", "stopped")
		if r.WasRunning {
			state = a.tr("运行中", "running")
		}
		enabled := a.tr("已禁用", "disabled")
		if r.WasEnabled {
			enabled = a.tr("已启用", "enabled")
		}
		out = append(out, a.tr("恢复点", "Restore")+" · "+r.SavedAt.Local().Format("2006-01-02 15:04:05"), enabled+" · "+state, r.Target.Key()+" · "+r.PlistPath)
	}
	return out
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
