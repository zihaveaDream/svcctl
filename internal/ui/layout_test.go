package ui

import (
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
	app := testModeApp(
		launchd.NewFake(),
		modeService{label: "AlphaAgent"},
		modeService{label: "BetaAgent"},
	)
	app.width = 120
	app.height = 24

	short := app.View()

	app.services[0].Description = strings.Repeat("long description ", 12)
	app.previewByLabel[app.services[0].Label] = []string{
		"first preview line",
		"second preview line",
		"third preview line",
	}
	long := app.View()

	assert.Equal(t, 24, lipgloss.Height(short))
	assert.Equal(t, lipgloss.Height(short), lipgloss.Height(long))
}
