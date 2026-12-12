package ui

import (
	"strings"
	"testing"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestHelp_AllSectionsAreReachableInSmallTerminal(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
	app.width, app.height = 60, 16
	_, _ = app.handleMainKey(runeKey('?'))
	require.Equal(t, ModeHelp, app.mode)

	var pages []string
	for {
		view := app.View()
		assert.Equal(t, app.height, lipgloss.Height(view))
		assert.LessOrEqual(t, lipgloss.Width(view), app.width)
		pages = append(pages, view)
		previous := app.helpOffset
		_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyPgDown})
		require.Nil(t, cmd)
		require.Equal(t, ModeHelp, app.mode)
		if app.helpOffset == previous {
			break
		}
	}
	allPages := strings.Join(pages, "\n")
	for _, section := range []string{"NORMAL mode", "JUMP mode", "CONTROL mode", "Proxy test screen", "Logs screen", "Power screen", "After editing service config", "Language:", "Help screen"} {
		assert.Contains(t, allPages, section)
	}
	assert.Contains(t, allPages, "https://api.ip.sb/ip")
	assert.Contains(t, allPages, "https://www.google.com")

	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyHome})
	assert.Zero(t, app.helpOffset)
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnd})
	assert.Positive(t, app.helpOffset)
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	assert.Equal(t, ModeMain, app.mode)
	_, _ = app.handleMainKey(runeKey('?'))
	assert.Zero(t, app.helpOffset)
}

func TestHelp_LanguageSwitchAndChineseLayout(t *testing.T) {
	app := testModeApp(t, launchd.NewFake())
	english := strings.Join(app.helpLines(), "\n")
	assert.Equal(t, -1, strings.IndexFunc(english, func(r rune) bool { return unicode.Is(unicode.Han, r) }))
	assert.Contains(t, english, `language = "zh" or "en"`)
	app.cfg.Language = "zh"
	app.width, app.height = 60, 16
	app.mode = ModeHelp
	var pages []string
	for {
		view := app.View()
		assert.Equal(t, app.height, lipgloss.Height(view))
		assert.LessOrEqual(t, lipgloss.Width(view), app.width)
		pages = append(pages, view)
		previous := app.helpOffset
		_, _ = app.Update(tea.KeyMsg{Type: tea.KeyPgDown})
		if app.helpOffset == previous {
			break
		}
	}
	allPages := strings.Join(pages, "\n")
	for _, section := range []string{"NORMAL 常规模式", "JUMP 跳转模式", "CONTROL 控制模式", "代理测试屏", "日志屏", "耗电诊断屏", "编辑服务配置后", "界面语言", "帮助屏"} {
		assert.Contains(t, allPages, section)
	}
	assert.Contains(t, allPages, "出口 IP")
	assert.Contains(t, allPages, "https://api.ip.sb/ip")
	assert.Contains(t, allPages, "https://www.google.com")
}

func TestHelp_QuitAndReturnKeepMainKeyMode(t *testing.T) {
	app := testModeApp(t, launchd.NewFake())
	app.mode, app.keyMode = ModeHelp, KeyModeControl
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())

	_, cmd = app.Update(runeKey('q'))
	assert.Nil(t, cmd)
	assert.Equal(t, ModeMain, app.mode)
	assert.Equal(t, KeyModeControl, app.keyMode)
}

func TestHelpSearchLogAndPowerNavigation(t *testing.T) {
	app := testModeApp(t, launchd.NewFake())
	for _, lang := range []string{"en", "zh"} {
		app.cfg.Language = lang
		text := strings.Join(app.helpLines(), "\n")
		for _, token := range []string{"state:running", "state:error", "state:disabled", "domain:user", "domain:system", "stdout", "stderr", "4 MiB"} {
			require.Contains(t, text, token)
		}
		require.GreaterOrEqual(t, strings.Count(text, "pgup / pgdown"), 4)
		require.GreaterOrEqual(t, strings.Count(text, "home / end"), 4)
	}
}
