package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
	"svcctl/internal/probe"
)

func TestServiceProxy_PrefersSelectedLivePort(t *testing.T) {
	var candidates []string
	m := probeServiceProxy(context.Background(), 123, []int{1080}, "socks5://127.0.0.1:1080",
		func(pid int) (probe.Listeners, error) {
			assert.Equal(t, 123, pid)
			return probe.Listeners{{Address: "127.0.0.1", Family: "IPv4", Port: 11802}}, nil
		},
		func(_ context.Context, proxies []string, timeout time.Duration) *probe.ProxyTestResult {
			candidates = proxies
			assert.Equal(t, 5*time.Second, timeout)
			return &probe.ProxyTestResult{IP: "203.0.113.1"}
		})
	require.NotEmpty(t, candidates)
	for _, candidate := range candidates {
		assert.Contains(t, candidate, ":11802")
		assert.NotContains(t, candidate, ":1080")
	}
	assert.True(t, m.livePorts)
	assert.Equal(t, []int{11802}, m.ports)
	assert.Equal(t, "203.0.113.1", m.result.IP)
}

func TestServiceProxy_WorksWithoutSvcctlProxy(t *testing.T) {
	m := probeServiceProxy(context.Background(), 123, nil, "",
		func(int) (probe.Listeners, error) {
			return probe.Listeners{{Address: "127.0.0.1", Family: "IPv4", Port: 11802}}, nil
		},
		func(_ context.Context, candidates []string, _ time.Duration) *probe.ProxyTestResult {
			assert.Contains(t, candidates, "socks5h://127.0.0.1:11802")
			assert.Contains(t, candidates, "http://127.0.0.1:11802")
			return &probe.ProxyTestResult{}
		})
	assert.Empty(t, m.result.Err)
}

func TestServiceProxy_NoEndpointDoesNotSendTraffic(t *testing.T) {
	m := probeServiceProxy(context.Background(), 0, nil, "",
		func(int) (probe.Listeners, error) { t.Fatal("must not probe a missing PID"); return nil, nil },
		func(context.Context, []string, time.Duration) *probe.ProxyTestResult {
			t.Fatal("must not fall back to a global or direct connection")
			return nil
		})
	assert.Contains(t, m.result.Err, "No proxy endpoint")
}

func TestServiceProxy_ConfiguredPortFallbackIsExplicit(t *testing.T) {
	m := probeServiceProxy(context.Background(), 123, []int{11802}, "",
		func(int) (probe.Listeners, error) { return nil, errors.New("permission denied") },
		func(_ context.Context, candidates []string, _ time.Duration) *probe.ProxyTestResult {
			assert.Contains(t, candidates, "socks5h://127.0.0.1:11802")
			return &probe.ProxyTestResult{}
		})
	assert.False(t, m.livePorts)
	assert.Contains(t, m.note, "permission denied")
	assert.Contains(t, m.note, "configured ports")
}

func TestProxyView_StartCancelAndIgnoreStaleResult(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria", pid: 123})
	defer app.cancelProxyTest()
	app.keyMode = KeyModeControl
	_, cmd := app.handleMainKey(runeKey('t'))
	require.NotNil(t, cmd)
	assert.Equal(t, ModeProxy, app.mode)
	assert.True(t, app.proxyTesting)
	oldID, key := app.proxyRunID, app.proxyServiceKey
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	assert.Equal(t, ModeMain, app.mode)
	assert.Nil(t, app.proxyCancel)
	assert.False(t, app.proxyTesting)
	_, _ = app.Update(proxyTestMsg{runID: oldID, key: key, pid: 123, result: &probe.ProxyTestResult{IP: "203.0.113.1"}})
	assert.Empty(t, app.lastProxy)
	_, _ = app.handleMainKey(runeKey('t'))
	_, _ = app.Update(proxyTestMsg{runID: oldID, key: key, pid: 123, result: &probe.ProxyTestResult{IP: "203.0.113.1"}})
	assert.True(t, app.proxyTesting)
	_, _ = app.Update(proxyTestMsg{runID: app.proxyRunID, key: key, pid: 123, label: "Hysteria",
		ports: []int{11802}, livePorts: true, result: &probe.ProxyTestResult{IP: "203.0.113.2"}})
	assert.False(t, app.proxyTesting)
	assert.Equal(t, "203.0.113.2", app.lastProxy[key].IP)
	assert.Equal(t, []int{11802}, app.portsByKey["user/Hysteria"])
}

func TestProxyView_CanRunAgainFromCompletedResult(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria", pid: 123})
	defer app.cancelProxyTest()
	app.keyMode = KeyModeControl

	_, firstCmd := app.handleMainKey(runeKey('t'))
	require.NotNil(t, firstCmd)
	firstID, key := app.proxyRunID, app.proxyServiceKey
	_, _ = app.Update(proxyTestMsg{
		runID: firstID, key: key, pid: 123, label: "Hysteria", result: &probe.ProxyTestResult{IP: "203.0.113.1"},
	})
	assert.False(t, app.proxyTesting)

	_, secondCmd := app.handleProxyKey(runeKey('t'))
	require.NotNil(t, secondCmd)
	secondID := app.proxyRunID
	assert.Greater(t, secondID, firstID)
	assert.True(t, app.proxyTesting)
	_, _ = app.Update(proxyTestMsg{
		runID: secondID, key: key, pid: 123, label: "Hysteria", result: &probe.ProxyTestResult{IP: "203.0.113.2"},
	})
	assert.False(t, app.proxyTesting)
	assert.Equal(t, "203.0.113.2", app.lastProxy[key].IP)
}

func TestProxyView_ShowsIndependentResultsAndScrolls(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
	app.cfg.Language = "en"
	app.mode, app.proxyServiceKey, app.proxyServiceName = ModeProxy, "user/Hysteria", "Hysteria"
	app.width, app.height = 60, 12
	app.proxyPorts = []int{11802}
	app.lastProxy[app.proxyServiceKey] = &probe.ProxyTestResult{
		Proxy: "socks5h://user:secret@127.0.0.1:11802", IP: "203.0.113.1",
		IPCheck: &probe.CurlResult{HTTPCode: 200, Duration: time.Second},
		Google:  &probe.CurlResult{Err: strings.Repeat("timeout ", 30)},
	}
	all := strings.Join(app.proxyLines(), "\n")
	assert.Contains(t, all, "203.0.113.1")
	assert.Contains(t, all, "Google")
	assert.Contains(t, all, "FAIL")
	assert.Contains(t, all, ":11802")
	assert.NotContains(t, all, "secret")
	start := app.View()
	assert.Equal(t, 12, lipgloss.Height(start))
	assert.LessOrEqual(t, lipgloss.Width(start), 60)
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnd})
	end := app.View()
	assert.NotEqual(t, start, end)
	assert.Contains(t, end, "timeout")
	assert.Equal(t, 12, lipgloss.Height(end))
	assert.LessOrEqual(t, lipgloss.Width(end), 60)
}

func TestProxyView_ColorsResultsAndSanitizesRemoteText(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })

	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
	app.cfg.Language = "zh"
	app.mode, app.proxyServiceKey, app.proxyServiceName = ModeProxy, "user/Hysteria", "Hysteria\x1b[2J"
	app.width, app.height = 100, 20
	app.proxyNote = "Live TCP listeners of selected service (PID 123)"
	result := &probe.ProxyTestResult{
		IP:      "203.0.113.1",
		IPCheck: &probe.CurlResult{HTTPCode: 200, Duration: time.Second},
		Google:  &probe.CurlResult{Err: "timeout\x1b[2J\x1b]0;spoof\a\r\nremote", Duration: 5 * time.Second},
	}
	app.lastProxy[app.proxyServiceKey] = result
	view := strings.Join(app.proxyLines(), "\n")
	assert.Contains(t, view, styleProxyPending.Render("! 部分成功"))
	assert.Contains(t, view, styleProxyIP.Render("203.0.113.1"))
	assert.Contains(t, view, styleProxySuccess.Render("✓ 可用"))
	assert.Contains(t, view, styleProxyFailure.Render("✗ 失败: timeout  remote"))
	assert.Contains(t, view, styleProxyMuted.Render("(HTTP 200, 1s)"))
	assert.Contains(t, view, styleProxyMuted.Render("来源: 当前服务实时 TCP 监听端口 (PID 123)"))
	assert.Contains(t, view, "\x1b[", "application colors must survive text sanitization")
	assert.NotContains(t, view, "\x1b[2J")
	assert.NotContains(t, view, "\x1b]")
	assert.NotContains(t, view, "spoof")

	result.Google = &probe.CurlResult{HTTPCode: 200}
	assert.Equal(t, styleProxySuccess.Render("✓ 测试通过"), app.renderProxySummary(result))
	result.IP, result.Google = "", &probe.CurlResult{HTTPCode: 503}
	assert.Equal(t, styleProxyFailure.Render("✗ 测试失败"), app.renderProxySummary(result))
	app.proxyTesting = true
	assert.Contains(t, strings.Join(app.proxyLines(), "\n"), styleProxyPending.Render("● 正在测试…"))
}

func TestProxyView_LocalizedColoredNarrowLayout(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })

	for _, language := range []string{"zh", "en"} {
		t.Run(language, func(t *testing.T) {
			app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
			app.cfg.Language = language
			app.mode, app.proxyServiceKey, app.proxyServiceName = ModeProxy, "user/Hysteria", "Hysteria"
			app.proxyNote = "Selected service has no running PID; using this service's configured ports"
			app.lastProxy[app.proxyServiceKey] = &probe.ProxyTestResult{
				IP:      "203.0.113.1",
				IPCheck: &probe.CurlResult{HTTPCode: 200},
				Google:  &probe.CurlResult{Err: strings.Repeat("timeout ", 20)},
			}
			all := ansi.Strip(strings.Join(app.proxyLines(), "\n"))
			if language == "zh" {
				assert.Contains(t, all, "代理连通性测试")
				assert.Contains(t, all, "! 部分成功")
				assert.Contains(t, all, "当前服务没有运行中的进程；使用该服务配置的端口")
				assert.Contains(t, app.renderProxy(), "重测")
			} else {
				assert.Contains(t, all, "Proxy connectivity test")
				assert.Contains(t, all, "! Partially successful")
				assert.Contains(t, all, "Selected service has no running PID")
				assert.Contains(t, app.renderProxy(), "retry")
			}
			for _, width := range []int{20, 34, 60} {
				app.width, app.height = width, 12
				app.proxyOffset = 0
				view := app.renderProxy()
				assert.Equal(t, 12, lipgloss.Height(view))
				assert.LessOrEqual(t, lipgloss.Width(view), width)
				failurePrefix := strings.Split(styleProxyFailure.Render("marker"), "marker")[0]
				for _, line := range app.proxyLines() {
					if strings.Contains(ansi.Strip(line), "timeout") {
						assert.Contains(t, line, failurePrefix, "wrapped errors must keep their color when scrolled")
						assert.True(t, strings.HasSuffix(line, "\x1b[0m"), "wrapped errors must reset color before the next row")
					}
				}
				_, _ = app.handleProxyKey(tea.KeyMsg{Type: tea.KeyEnd})
				view = app.renderProxy()
				assert.Equal(t, 12, lipgloss.Height(view))
				assert.LessOrEqual(t, lipgloss.Width(view), width)
			}
		})
	}
}

func TestProxy_InvalidTargetNeverStarts(t *testing.T) {
	for _, reason := range []string{"missing", "parse", "conflict", "no-path", "changed"} {
		t.Run(reason, func(t *testing.T) {
			app := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha", pid: 123})
			s := app.current()
			switch reason {
			case "missing":
				s.Missing = true
			case "parse":
				s.LoadError = "parse error"
			case "conflict":
				s.Sources = []string{"/one", "/two"}
			case "no-path":
				s.PlistPath = ""
			case "changed":
				app.mode = ModeProxy
				app.proxyServiceKey = "system/Alpha"
			}
			defer app.cancelProxyTest()
			cmd := app.cmdCurlTest()
			require.False(t, app.proxyTesting)
			require.Nil(t, app.proxyCancel)
			require.True(t, cmd().(toastMsg).err)
		})
	}
}

func TestServiceProxy_IPv6OrNonLoopback(t *testing.T) {
	for _, address := range []string{"::1", "2001:db8::1"} {
		t.Run(address, func(t *testing.T) {
			var got []string
			m := probeServiceProxy(context.Background(), 42, []int{1234}, "http://user:pass@127.0.0.1:1080", func(pid int) (probe.Listeners, error) {
				require.Equal(t, 42, pid)
				return probe.Listeners{{Address: address, Family: "IPv6", Port: 1080}}, nil
			}, func(_ context.Context, urls []string, _ time.Duration) *probe.ProxyTestResult {
				got = urls
				return &probe.ProxyTestResult{}
			})
			require.True(t, m.livePorts)
			require.Equal(t, []int{1080}, m.ports)
			if address == "::1" {
				require.Equal(t, []string{"socks5h://[::1]:1080", "http://[::1]:1080"}, got)
			} else {
				require.Empty(t, got)
				require.Contains(t, m.note, "non-loopback")
				require.Contains(t, m.result.Err, "No eligible")
			}
		})
	}
}
