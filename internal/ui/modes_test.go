package ui

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/restore"
)

func TestNormalMode_DoesNotRunServiceControlKeys(t *testing.T) {
	fake := launchd.NewFake()
	app := testModeApp(t, fake, modeService{label: "SafariAgent", pid: 101})

	_, cmd := app.handleMainKey(runeKey('S'))

	assert.Nil(t, cmd)
	assert.Empty(t, fake.StartLog)
	assert.Equal(t, KeyModeNormal, app.keyMode)
}

func TestControlMode_RunsServiceControlKeys(t *testing.T) {
	fake := launchd.NewFake()
	app := testModeApp(t, fake, modeService{label: "SafariAgent", pid: 101})

	sourceFixture(t, app)
	_, cmd := app.handleMainKey(runeKey('c'))
	require.Nil(t, cmd)
	require.Equal(t, KeyModeControl, app.keyMode)

	_, cmd = app.handleMainKey(runeKey('S'))
	require.NotNil(t, cmd)
	_ = cmd()

	assert.Equal(t, []string{"user/SafariAgent " + app.current().PlistPath}, fake.StartLog)
}

func TestJumpMode_CyclesByInitial(t *testing.T) {
	app := testModeApp(t,
		launchd.NewFake(),
		modeService{label: "AlphaAgent"},
		modeService{label: "SafariAgent"},
		modeService{label: "SlackAgent"},
	)

	_, _ = app.handleMainKey(runeKey('f'))
	_, _ = app.handleMainKey(runeKey('S'))
	assert.Equal(t, 1, app.selected)

	_, _ = app.handleMainKey(runeKey('S'))
	assert.Equal(t, 2, app.selected)
}

func TestJumpMode_SortsByPIDAndPreservesSelection(t *testing.T) {
	fake := launchd.NewFake()
	app := testModeApp(t,
		fake,
		modeService{label: "AlphaAgent", pid: 20},
		modeService{label: "BetaAgent", pid: 10},
		modeService{label: "ZedAgent"},
	)
	app.selected = 0

	_, _ = app.handleMainKey(runeKey('f'))
	_, _ = app.handleMainKey(runeKey('p'))

	require.Equal(t, SortPID, app.sortField)
	assert.Equal(t, "BetaAgent", app.services[0].Label)
	assert.Equal(t, "AlphaAgent", app.services[1].Label)
	assert.Equal(t, "ZedAgent", app.services[2].Label)
	assert.Equal(t, 1, app.selected)
}

func TestModeGuideText_ExplainsModeSwitching(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "SafariAgent"})

	assert.Contains(t, app.modeGuideText(), "f -> JUMP")
	assert.Contains(t, app.modeGuideText(), "c -> CONTROL")

	app.keyMode = KeyModeJump
	assert.Contains(t, app.modeGuideText(), "enter -> CONTROL")
	assert.Contains(t, app.modeGuideText(), "p sort by PID")

	app.keyMode = KeyModeControl
	assert.Contains(t, app.modeGuideText(), "f -> JUMP")
	assert.Contains(t, app.modeGuideText(), "esc/q -> NORMAL")
}

func TestKeyHints_LanguageSwitchKeepsKeys(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "SafariAgent"})
	for _, mode := range []KeyMode{KeyModeNormal, KeyModeJump, KeyModeControl} {
		app.keyMode = mode
		app.cfg.Language = "en"
		english := app.modeKeyHints()
		app.cfg.Language = "zh"
		chinese := app.modeKeyHints()
		require.Len(t, chinese, len(english))
		for i := range english {
			assert.Equal(t, english[i].Key, chinese[i].Key)
			assert.NotEqual(t, english[i].Action, chinese[i].Action)
		}
	}

	app.keyMode = KeyModeControl
	assert.Contains(t, app.modeGuideText(), "t 代理测试")
	assert.Contains(t, app.modeGuideText(), "p 端口探测")
	assert.Contains(t, app.modeKeyHints(), keyHint{Key: "S", Action: "启动"})
	assert.Contains(t, app.modeKeyHints(), keyHint{Key: "p", Action: "端口"})
	assert.Contains(t, app.modeKeyHints(), keyHint{Key: "t", Action: "代理测试"})
	assert.Equal(t, "名称 升序", app.sortLabel())
	app.sortField, app.sortDesc = SortPID, true
	assert.Equal(t, "PID 降序", app.sortLabel())
}

func TestLanguage_DefaultAndJumpFeedback(t *testing.T) {
	assert.Equal(t, "中文", (&App{}).tr("中文", "English"))
	app := testModeApp(t, launchd.NewFake(), modeService{label: "AlphaAgent"})
	app.cfg.Language = "zh"
	cmd := app.jumpToInitial('z')
	require.NotNil(t, cmd)
	assert.Equal(t, "没有以 Z 开头的服务", cmd().(toastMsg).text)
	app.cfg.Language = "en"
	cmd = app.jumpToInitial('z')
	require.NotNil(t, cmd)
	assert.Equal(t, "no service starts with Z", cmd().(toastMsg).text)
}

type modeService struct {
	label string
	pid   int
}

func testModeApp(t *testing.T, fake *launchd.FakeController, specs ...modeService) *App {
	t.Helper()
	cfg := config.Defaults()
	cfg.Language = "en"
	services := make([]*discover.Service, 0, len(specs))
	for _, spec := range specs {
		services = append(services, testService(spec.label))
	}
	app := NewApp(cfg, "", fake, services)
	app.restoreStore = restore.New(filepath.Join(t.TempDir(), "restore.json"))
	for i, s := range services {
		st := &launchd.Status{
			Label:   s.Label,
			Target:  s.Target.WithDefaultLabel(s.Label),
			State:   launchd.StateStopped,
			Enabled: true, EnabledKnown: true,
			PID: specs[i].pid,
		}
		fake.Set(s.Label, st)
		app.statuses[serviceKey(s)] = st
		app.statusUpdatedAt[serviceKey(s)] = time.Now()
	}
	return app
}

func testService(label string) *discover.Service {
	return &discover.Service{
		Label:      label,
		Display:    label,
		PlistPath:  fmt.Sprintf("/tmp/%s.plist", label),
		Target:     launchd.UserTarget(label),
		Registered: true,
	}
}

func runeKey(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}
