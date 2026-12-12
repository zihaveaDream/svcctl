package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestWrapListHint_AllowsSelectedDescriptionToWrap(t *testing.T) {
	lines := wrapListHint("BetterAndBetter 自动化/手势增强工具的后台服务。", 28, 2)

	require.Len(t, lines, 2)
	for _, line := range lines {
		assert.LessOrEqual(t, lipgloss.Width(line), 28)
	}
}

func TestRenderKeyHints_UsesCompactKeyCaps(t *testing.T) {
	out := renderKeyHints([]keyHint{
		{Key: "S", Action: "start"},
		{Key: "D", Action: "disable+stop"},
		{Key: "P", Action: "power"},
	}, 80)

	assert.Contains(t, out, "S")
	assert.Contains(t, out, "start")
	assert.Contains(t, out, "disable+stop")
	assert.Contains(t, out, "power")
	assert.LessOrEqual(t, lipgloss.Width(out), 80)
}

func TestServiceRow_SystemServicesStaySingleLine(t *testing.T) {
	row := serviceRow("●", "uuremote daemon", "", "sys", "[13802]", 36, true)

	assert.Contains(t, row, "uuremote daemon")
	assert.Contains(t, row, "sys")
	assert.Contains(t, row, "[13802]")
	assert.NotContains(t, row, "\n")
	assert.LessOrEqual(t, lipgloss.Width(row), 36)
}

func TestRenderFrame_AnchorsContentAtTop(t *testing.T) {
	app := &App{width: 48, height: 8}

	out := app.renderFrame("panel")
	lines := strings.Split(out, "\n")

	require.Len(t, lines, 8)
	assert.Equal(t, "panel", strings.TrimSpace(lines[0]))
}

func TestMainView_HeightStaysFixedWhenTextContentChanges(t *testing.T) {
	app := testModeApp(t,
		launchd.NewFake(),
		modeService{label: "AlphaAgent"},
		modeService{label: "BetaAgent"},
	)
	app.width = 120
	app.height = 24

	short := app.View()

	app.services[0].Description = strings.Repeat("long description ", 12)
	app.previewByKey[serviceKey(app.services[0])] = []string{
		"first preview line",
		"second preview line",
		"third preview line",
	}
	long := app.View()

	assert.Equal(t, 24, lipgloss.Height(short))
	assert.Equal(t, lipgloss.Height(short), lipgloss.Height(long))
}

func TestRenderKeyHints_WrapsWithoutDroppingLaterCommands(t *testing.T) {
	out := renderKeyHints([]keyHint{
		{Key: "S", Action: "start"},
		{Key: "D", Action: "disable+stop"},
		{Key: "p", Action: "ports"},
		{Key: "t", Action: "proxy test"},
		{Key: "E", Action: "svcctl config"},
	}, 28)

	assert.Greater(t, lipgloss.Height(out), 1)
	assert.LessOrEqual(t, lipgloss.Width(out), 28)
	assert.Contains(t, out, "ports")
	assert.Contains(t, out, "proxy test")
	assert.Contains(t, out, "svcctl config")
}

func TestControlFooter_AllActionsRemainVisibleAtNarrowWidths(t *testing.T) {
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
			app.keyMode = KeyModeControl
			app.width, app.height = width, 24
			app.toast = "ready"

			footer := app.renderFooter(120)
			for _, action := range []string{
				"start", "stop", "enable", "disable", "disable+stop", "restore", "restart",
				"ports", "proxy test", "logs", "service config", "svcctl config", "power",
				"hide/show", "jump", "move", "normal", "help", "quit",
			} {
				assert.Contains(t, footer, action)
			}
			assert.LessOrEqual(t, lipgloss.Width(footer), width-styleApp.GetHorizontalFrameSize())
			assert.Equal(t, 24, lipgloss.Height(app.View()))
			assert.LessOrEqual(t, lipgloss.Width(app.View()), width)
		})
	}
}

func TestControlFooter_ChineseActionsRemainVisibleAtNarrowWidths(t *testing.T) {
	for _, width := range []int{60, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
			app.cfg.Language = "zh"
			app.keyMode = KeyModeControl
			app.width, app.height = width, 24
			app.toast = "就绪"
			view := app.View()
			for _, action := range []string{"启动", "停止", "启用", "禁用", "禁用并停止", "恢复", "重启", "端口", "代理测试", "日志", "服务配置", "svcctl 配置", "耗电诊断", "显示/隐藏", "跳转", "移动", "常规模式", "帮助", "退出"} {
				assert.Contains(t, view, action)
			}
			assert.Equal(t, 24, lipgloss.Height(view))
			assert.LessOrEqual(t, lipgloss.Width(view), width)
		})
	}
}

func TestMainView_NarrowTerminalFitsSystemServiceAndChineseDescription(t *testing.T) {
	for _, width := range []int{60, 80, 120} {
		for _, keyMode := range []KeyMode{KeyModeNormal, KeyModeJump, KeyModeControl} {
			t.Run(fmt.Sprintf("%d/%d", width, keyMode), func(t *testing.T) {
				app := testModeApp(t, launchd.NewFake(), modeService{label: "VeryLongSystemServiceLabel", pid: 123456})
				app.width, app.height, app.keyMode = width, 24, keyMode
				st := app.statuses[serviceKey(app.services[0])]
				app.services[0].Target = launchd.SystemTarget(app.services[0].Label)
				app.statuses[serviceKey(app.services[0])] = st
				app.services[0].Description = strings.Repeat("中文系统服务说明", 8)
				st.Enabled = false

				view := app.View()
				assert.Equal(t, 24, lipgloss.Height(view))
				assert.LessOrEqual(t, lipgloss.Width(view), width)
				assert.Contains(t, view, "help")
				if keyMode == KeyModeControl {
					assert.Contains(t, view, "proxy test")
					assert.Contains(t, view, "ports")
				}
			})
		}
	}
}

func TestPanelWidths_PreservesRegularTerminalLayout(t *testing.T) {
	app := &App{width: 120}
	list, detail := app.panelWidths()
	assert.Equal(t, 42, list)
	assert.Equal(t, 65, detail)
}

func TestServiceRow_NarrowWidthPreservesANSIAndFits(t *testing.T) {
	row := serviceRow(dot(true, false, false), "系统服务长名称", "off", "sys", "[123456]", 19, true)
	assert.NotContains(t, row, "\n")
	assert.LessOrEqual(t, lipgloss.Width(row), 19)
}

func TestWrapKeyHints_RespectsANSIAndChineseDisplayWidth(t *testing.T) {
	out := wrapKeyHints([]keyHint{
		{Key: "p", Action: "端口探测"},
		{Key: "t", Action: "代理测试"},
	}, 14)

	assert.Contains(t, out, "端口探测")
	assert.Contains(t, out, "代理测试")
	assert.LessOrEqual(t, lipgloss.Width(out), 14)
}

func TestMainViewportAcrossWindowSizes(t *testing.T) {
	specs := make([]modeService, 100)
	for i := range specs {
		specs[i].label = fmt.Sprintf("item%03d", i)
	}
	a := testModeApp(t, launchd.NewFake(), specs...)
	a.selected = 99
	a.current().Display = "末项服务" + strings.Repeat("中文服务", 12)
	a.current().Description = strings.Repeat("中文说明", 30)
	a.toast, a.toastErr = "test issue", true
	for _, size := range [][2]int{{34, 12}, {60, 16}, {80, 24}, {120, 24}} {
		a.width, a.height = size[0], size[1]
		for _, lang := range []string{"zh", "en"} {
			a.cfg.Language = lang
			for _, mode := range []KeyMode{KeyModeNormal, KeyModeJump, KeyModeControl} {
				a.keyMode = mode
				view := a.View()
				if a.compactMain() {
					view = a.renderCompactMain()
				}
				require.Equal(t, a.height, lipgloss.Height(view), view)
				require.LessOrEqual(t, lipgloss.Width(view), a.width, view)
				require.Contains(t, view, "末项服务")
				require.Contains(t, view, "user/item099")
				require.Contains(t, view, "test issue")
				require.NotContains(t, view, "item000")
			}
		}
	}
}
