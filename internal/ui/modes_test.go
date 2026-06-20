package ui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
)

func TestNormalMode_DoesNotRunServiceControlKeys(t *testing.T) {
	fake := launchd.NewFake()
	app := testModeApp(fake, modeService{label: "SafariAgent", pid: 101})

	_, cmd := app.handleMainKey(runeKey('S'))

	assert.Nil(t, cmd)
	assert.Empty(t, fake.StartLog)
	assert.Equal(t, KeyModeNormal, app.keyMode)
}

func TestControlMode_RunsServiceControlKeys(t *testing.T) {
	fake := launchd.NewFake()
	app := testModeApp(fake, modeService{label: "SafariAgent", pid: 101})

	_, cmd := app.handleMainKey(runeKey('c'))
	require.Nil(t, cmd)
	require.Equal(t, KeyModeControl, app.keyMode)

	_, cmd = app.handleMainKey(runeKey('S'))
	require.NotNil(t, cmd)
	_ = cmd()

	assert.Equal(t, []string{"user/SafariAgent /tmp/SafariAgent.plist"}, fake.StartLog)
}

func TestJumpMode_CyclesByInitial(t *testing.T) {
	app := testModeApp(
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
	app := testModeApp(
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
	app := testModeApp(launchd.NewFake(), modeService{label: "SafariAgent"})

	assert.Contains(t, app.modeGuideText(), "f -> JUMP")
	assert.Contains(t, app.modeGuideText(), "c -> CONTROL")

	app.keyMode = KeyModeJump
	assert.Contains(t, app.modeGuideText(), "enter -> CONTROL")
	assert.Contains(t, app.modeGuideText(), "p sort by PID")

	app.keyMode = KeyModeControl
	assert.Contains(t, app.modeGuideText(), "f -> JUMP")
	assert.Contains(t, app.modeGuideText(), "esc/q -> NORMAL")
}

type modeService struct {
	label string
	pid   int
}

func testModeApp(fake *launchd.FakeController, specs ...modeService) *App {
	cfg := config.Defaults()
	services := make([]*discover.Service, 0, len(specs))
	for _, spec := range specs {
		services = append(services, testService(spec.label))
	}
	app := NewApp(cfg, "", fake, services)
	for i, s := range services {
		st := &launchd.Status{
			Label:   s.Label,
			Target:  s.Target.WithDefaultLabel(s.Label),
			State:   launchd.StateStopped,
			Enabled: true,
			PID:     specs[i].pid,
		}
		fake.Set(s.Label, st)
		app.statuses[s.Label] = st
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
