package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"svcctl/internal/probe"
)

var (
	styleProxyTitle   = lipgloss.NewStyle().Bold(true)
	styleProxySuccess = lipgloss.NewStyle().Foreground(colorRunning).Bold(true)
	styleProxyPending = lipgloss.NewStyle().Foreground(colorMissing).Bold(true)
	styleProxyFailure = lipgloss.NewStyle().Foreground(colorCrashed).Bold(true)
	styleProxyIP      = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
	styleProxyMuted   = lipgloss.NewStyle().Foreground(colorStopped)
)

// Strip terminal sequences from remote errors and service metadata before adding
// application styles. Keep dynamic values on one line so they cannot spoof rows.
func cleanProxyText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, ansi.Strip(value))
}

func proxyCheckOK(r *probe.CurlResult) bool {
	return r != nil && r.Err == "" && r.HTTPCode >= 200 && r.HTTPCode < 400
}

func (a *App) renderProxySummary(r *probe.ProxyTestResult) string {
	if r == nil {
		return styleProxyPending.Render(a.tr("● 未测试", "● Not tested"))
	}
	ipOK, googleOK := r.IP != "", proxyCheckOK(r.Google)
	switch {
	case ipOK && googleOK:
		return styleProxySuccess.Render(a.tr("✓ 测试通过", "✓ All checks passed"))
	case ipOK || googleOK:
		return styleProxyPending.Render(a.tr("! 部分成功", "! Partially successful"))
	default:
		return styleProxyFailure.Render(a.tr("✗ 测试失败", "✗ Test failed"))
	}
}

func (a *App) renderProxyIP(ip string) string {
	if ip == "" {
		return styleProxyFailure.Render(a.tr("未获取", "Unavailable"))
	}
	return styleProxyIP.Render(cleanProxyText(ip))
}

func (a *App) proxyCheckStatus(r *probe.CurlResult) string {
	if r == nil {
		return a.tr("● 未测试", "● Not tested")
	}
	if r.Err != "" {
		return a.tr("✗ 失败", "✗ FAIL") + ": " + a.proxyMessage(r.Err)
	}
	if !proxyCheckOK(r) {
		return a.tr("✗ 失败", "✗ FAIL")
	}
	return a.tr("✓ 可用", "✓ OK")
}

func proxyCheckTiming(r *probe.CurlResult) string {
	return fmt.Sprintf("(HTTP %d, %s)", r.HTTPCode, r.Duration.Round(time.Millisecond))
}

func (a *App) renderProxyCheck(r *probe.CurlResult) string {
	if r == nil {
		return styleProxyPending.Render(a.proxyCheckStatus(r))
	}
	style := styleProxyFailure
	if proxyCheckOK(r) {
		style = styleProxySuccess
	}
	return style.Render(a.proxyCheckStatus(r)) + " " + styleProxyMuted.Render(proxyCheckTiming(r))
}

// The probe layer retains stable diagnostics for callers. Translate its own
// messages at display time, while preserving original curl/OS errors verbatim.
func (a *App) proxyMessage(message string) string {
	message = cleanProxyText(message)
	if a.tr("zh", "en") == "en" {
		return message
	}
	return strings.NewReplacer(
		"No eligible local listener", "没有可用的本机回环监听地址",
		"unknown listener address or family skipped", "已跳过地址或地址族未知的监听项",
		"non-loopback listeners skipped", "已跳过非回环监听地址",
		"Live TCP listeners of selected service (PID ", "当前服务实时 TCP 监听端口 (PID ",
		"; using this service's configured ports", "；使用该服务配置的端口",
		"; using this service's configured proxy", "；使用该服务配置的代理",
		"No live TCP listeners found for selected service", "未发现当前服务的实时 TCP 监听端口",
		"Selected service has no running PID", "当前服务没有运行中的进程",
		"Port discovery failed: ", "端口探测失败：",
		"No proxy endpoint found. Start the selected service to discover its listening port.", "未找到代理端点。请启动当前服务以探测其监听端口。",
		"proxy could not reach either IP lookup or Google", "代理无法访问出口 IP 查询服务和 Google",
		"IP lookup did not return a valid IP address", "出口 IP 查询未返回有效的 IP 地址",
		"no proxy listening port found for this service", "未找到该服务的代理监听端口",
		"empty proxy URL", "代理地址为空",
		"context deadline exceeded", "测试超时",
		"context canceled", "测试已取消",
	).Replace(message)
}
