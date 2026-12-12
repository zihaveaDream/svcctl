package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/buildinfo"
	"svcctl/internal/config"
	"svcctl/internal/launchd"
)

func TestConfigReload_ChangesLanguageOnUpdateAndPreservesSelection(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"}, modeService{label: "Hysteria"})
	app.selected, app.keyMode = 1, KeyModeControl
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Language, cfg.ScanDirs = "zh", []string{dir}
	cfg.Services = []config.Service{{Label: "Alpha"}, {Label: "Hysteria"}}
	path := filepath.Join(dir, "config.toml")
	require.NoError(t, config.Write(path, cfg))
	app.cfgPath = path
	_, cmd := app.Update(editorDoneMsg{target: targetSvcctlConfig, wasModified: true})
	require.NotNil(t, cmd)
	// Reading disk alone must not mutate the Bubble Tea model.
	msg := cmd()
	assert.Equal(t, "en", app.cfg.Language)
	_, _ = app.Update(msg)
	assert.Equal(t, "zh", app.cfg.Language)
	assert.Equal(t, "Hysteria", app.current().Label)
	assert.Contains(t, app.renderFooter(120), "端口")
	assert.Contains(t, app.renderDetail(24), "模式")

	cfg.Language = "en"
	require.NoError(t, config.Write(path, cfg))
	_, _ = app.Update(app.reloadConfig()())
	assert.Equal(t, "en", app.cfg.Language)
	assert.Equal(t, "Hysteria", app.current().Label)
	assert.Contains(t, app.renderFooter(120), "ports")
}

func TestConfigReload_InvalidLanguageKeepsCurrentConfig(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
	oldConfig := app.cfg
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("language = \"fr\"\n"), 0o600))
	app.cfgPath = path
	_, cmd := app.Update(app.reloadConfig()())
	require.NotNil(t, cmd)
	assert.True(t, cmd().(toastMsg).err)
	assert.Same(t, oldConfig, app.cfg)
	assert.Equal(t, "Hysteria", app.current().Label)
}

func TestListVersion_FitsExistingTitleRow(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
	for _, width := range []int{60, 80, 120} {
		app.width, app.height = width, 24
		view := app.View()
		assert.Contains(t, view, "svcctl")
		assert.Contains(t, view, buildinfo.Short())
		assert.LessOrEqual(t, lipgloss.Width(view), width)
		assert.Equal(t, 24, lipgloss.Height(view))
	}
}
