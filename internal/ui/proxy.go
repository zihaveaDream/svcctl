package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"svcctl/internal/probe"
)

func (a *App) cmdCurlTest() tea.Cmd {
	s := a.current()
	if !s.Operable() || (a.mode == ModeProxy && serviceKey(s) != a.proxyServiceKey) {
		return func() tea.Msg { return toastMsg{text: "no service selected", err: true} }
	}
	if a.portProbeKey == serviceKey(s) {
		a.cancelPortProbe()
		if a.toastPending && a.serviceOperation == nil {
			a.toastPending = false
			a.toast = ""
		}
	}
	a.cancelProxyTest()
	a.mode = ModeProxy
	a.proxyServiceKey, a.proxyServiceName = serviceKey(s), s.Display
	a.proxyPorts, a.proxyNote, a.proxyOffset = nil, "", 0
	a.proxyTesting = true
	delete(a.lastProxy, a.proxyServiceKey)
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	a.proxyCancel = cancel
	// Snapshot the selection: asynchronous results must stay with this service.
	key, label, runID, version := a.proxyServiceKey, s.Label, a.proxyRunID, a.configVersion
	pid := 0
	if st := a.statuses[serviceKey(s)]; st != nil {
		pid = st.PID
	}
	configuredPorts, configuredProxy := append([]int(nil), s.Ports...), s.Proxy
	return a.jobs.command(func() tea.Msg {
		defer cancel()
		m := probeServiceProxy(ctx, pid, configuredPorts, configuredProxy,
			func(pid int) (probe.Listeners, error) { return probe.ListenersContext(ctx, pid) }, probe.TestProxy)
		m.runID, m.key, m.label, m.version, m.pid = runID, key, label, version, pid
		return m
	})
}

// Live listeners take precedence over optional metadata in svcctl config.
// Dependencies are passed explicitly so tests never probe real user services.
func probeServiceProxy(ctx context.Context, pid int, configuredPorts []int, configuredProxy string,
	listenersFn func(int) (probe.Listeners, error),
	testFn func(context.Context, []string, time.Duration) *probe.ProxyTestResult,
) proxyTestMsg {
	m := proxyTestMsg{}
	var candidates []string
	if pid > 0 {
		listeners, err := listenersFn(pid)
		if err != nil {
			m.lookupFailed = true
			m.note = "Port discovery failed: " + err.Error()
		} else if len(listeners) > 0 {
			m.ports, m.livePorts = listeners.Ports(), true
			m.note = fmt.Sprintf("Live TCP listeners of selected service (PID %d)", pid)
			var note string
			candidates, note = probe.LiveProxyCandidates(listeners, configuredProxy)
			if note != "" {
				m.note += "; " + note
			}
		} else {
			m.note = "No live TCP listeners found for selected service"
		}
	} else {
		m.note = "Selected service has no running PID"
	}
	if err := ctx.Err(); err != nil {
		m.result = &probe.ProxyTestResult{Err: err.Error()}
		return m
	}
	if !m.livePorts {
		m.ports = slices.Clone(configuredPorts)
		slices.Sort(m.ports)
		m.ports = slices.Compact(m.ports)
		if len(m.ports) > 0 {
			m.note += "; using this service's configured ports"
		} else if configuredProxy != "" {
			m.note += "; using this service's configured proxy"
		}
		candidates = probe.ProxyCandidates(m.ports, configuredProxy)
	}
	if m.livePorts && len(candidates) == 0 {
		m.result = &probe.ProxyTestResult{Err: "No eligible local listener"}
		return m
	}
	if len(candidates) == 0 {
		m.result = &probe.ProxyTestResult{Err: "No proxy endpoint found. Start the selected service to discover its listening port."}
		return m
	}
	m.result = testFn(ctx, candidates, 5*time.Second)
	return m
}

func (a *App) cancelProxyTest() {
	if a.proxyCancel != nil {
		a.proxyCancel()
		a.proxyCancel = nil
	}
	a.proxyRunID++
	a.proxyTesting = false
}

func (a *App) handleProxyKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		a.cancelProxyTest()
		return a, tea.Quit
	case "q", "esc":
		a.cancelProxyTest()
		a.mode = ModeMain
		return a, nil
	case "r", "t":
		return a, a.cmdCurlTest()
	case "j", "down":
		a.proxyOffset++
	case "k", "up":
		a.proxyOffset--
	case "pgdown":
		a.proxyOffset += a.proxyBodyHeight()
	case "pgup":
		a.proxyOffset -= a.proxyBodyHeight()
	case "home":
		a.proxyOffset = 0
	case "end":
		a.proxyOffset = len(a.proxyLines())
	}
	a.proxyOffset = min(max(0, a.proxyOffset), max(0, len(a.proxyLines())-a.proxyBodyHeight()))
	return a, nil
}

func (a *App) proxyBodyHeight() int {
	if a.height <= 0 {
		return 22
	}
	return max(1, a.height-styleApp.GetVerticalFrameSize()-1)
}

func (a *App) proxyViewWidth() int {
	if a.width <= 0 {
		return 100
	}
	return max(1, a.width-styleApp.GetHorizontalFrameSize())
}

func (a *App) proxyLines() []string {
	var b strings.Builder
	fmt.Fprintln(&b, styleProxyTitle.Render(a.tr("代理连通性测试", "Proxy connectivity test")))
	fmt.Fprintf(&b, "%s: %s\n", a.tr("服务", "Service"), cleanProxyText(a.proxyServiceName))
	if a.proxyTesting {
		fmt.Fprintln(&b, styleProxyPending.Render(a.tr("● 正在测试…", "● Testing…")))
		fmt.Fprintln(&b, a.tr("正在探测当前服务的监听端口并测试 SOCKS5 / HTTP 代理…", "Discovering this service's listeners and testing SOCKS5 / HTTP proxies…"))
		fmt.Fprintln(&b, a.tr("ip.sb：查询出口 IP    Google：检查 HTTPS 连通性", "ip.sb: look up exit IP    Google: check HTTPS connectivity"))
		fmt.Fprintln(&b, styleProxyMuted.Render(a.tr("最多等待 20 秒；q/Esc 返回并取消，r/t 重新测试。", "Wait up to 20 seconds; q/Esc cancels and returns, r/t retries.")))
	} else {
		if r := a.lastProxy[a.proxyServiceKey]; r != nil {
			fmt.Fprintln(&b, a.renderProxySummary(r))
			fmt.Fprintf(&b, "%s: %s\n", a.tr("出口 IP", "Exit IP"), a.renderProxyIP(r.IP))
			fmt.Fprintf(&b, "Google: %s\n", a.renderProxyCheck(r.Google))
			fmt.Fprintf(&b, "ip.sb: %s\n", a.renderProxyCheck(r.IPCheck))
			if r.Proxy != "" {
				fmt.Fprintf(&b, "\n%s: %s\n", a.tr("代理", "Proxy"), cleanProxyText(probe.MaskProxy(r.Proxy)))
			}
			if r.Err != "" {
				fmt.Fprintln(&b, styleProxyFailure.Render(a.tr("错误", "Error")+": "+a.proxyMessage(r.Err)))
			}
		}
		if a.proxyNote != "" {
			fmt.Fprintln(&b, styleProxyMuted.Render(a.tr("来源", "Source")+": "+a.proxyMessage(a.proxyNote)))
		}
		if len(a.proxyPorts) > 0 {
			fmt.Fprintln(&b, styleProxyMuted.Render(fmt.Sprintf("%s: %v", a.tr("监听端口", "Ports"), a.proxyPorts)))
		}
		fmt.Fprintln(&b, styleProxyMuted.Render(a.tr("测试地址", "Test URLs")+": https://api.ip.sb/ip · https://www.google.com"))
	}
	// Dynamic text is cleaned before styling; ANSI-aware wrapping preserves our colors.
	content := strings.TrimRight(b.String(), "\n")
	var lines []string
	for _, line := range strings.Split(content, "\n") {
		wrapped := strings.Split(ansi.Hardwrap(line, a.proxyViewWidth(), true), "\n")
		if len(wrapped) == 1 {
			lines = append(lines, line)
			continue
		}
		// Cut each wrapped row from the original styled line. This carries its
		// ANSI open/reset sequences so scrolling never loses or leaks colors.
		left := 0
		for _, row := range wrapped {
			right := left + ansi.StringWidth(row)
			lines = append(lines, ansi.Cut(line, left, right))
			left = right
		}
	}
	return lines
}

func (a *App) renderProxy() string {
	lines := a.proxyLines()
	height := a.proxyBodyHeight()
	offset := min(max(0, a.proxyOffset), max(0, len(lines)-height))
	end := min(len(lines), offset+height)
	body := strings.Join(lines[offset:end], "\n")
	body = lipgloss.NewStyle().Height(height).Render(body)
	hint := a.tr("r/t 重测  q/Esc 返回  ↑/↓ 滚动  PgUp/PgDn 翻页  Home/End 首尾  ^C 退出", "r/t retry  q/Esc back  ↑/↓ scroll  PgUp/PgDn page  Home/End first/last  ^C quit")
	if len(lines) > height {
		hint = fmt.Sprintf("%d-%d/%d  ", offset+1, end, len(lines)) + hint
	}
	return a.renderFrame(body + "\n" + truncate(hint, a.proxyViewWidth()))
}
