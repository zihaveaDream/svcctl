package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestEditDecisionIsBoundToFileAndTarget(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, key := range []tea.KeyMsg{runeKey('y'), runeKey('Y'), {Type: tea.KeyEnter}, runeKey('n'), runeKey('N'), runeKey('q'), {Type: tea.KeyEsc}} {
			f := launchd.NewFake()
			a := testModeApp(t, f, modeService{label: "Alpha"})
			sourceFixture(t, a)
			a.cfg.Language = lang
			a.current().ConfigPath = "/demo/config.toml"
			m := editorDoneMsg{key: serviceKey(a.current()), target: targetServiceConfig, path: a.current().ConfigPath, wasModified: true}
			a.Update(m)
			require.Equal(t, ModeConfirm, a.mode)
			require.NotContains(t, a.View(), "[y/N]")
			for _, text := range []string{"Alpha", "user/Alpha", "/demo/config.toml", "Enter", "Esc"} {
				require.Contains(t, a.View(), text)
			}
			_, cmd := a.Update(key)
			if key.String() == "y" || key.String() == "Y" || key.Type == tea.KeyEnter {
				require.NotNil(t, cmd)
				cmd()
				require.Equal(t, []string{"user/Alpha"}, f.RestLog)
			} else {
				require.Nil(t, cmd)
				require.Empty(t, f.RestLog)
			}
			require.Equal(t, ModeMain, a.mode)
		}
	}
}

func TestEditorSkipsStaleRestart(t *testing.T) {
	for _, change := range []func(*App){
		func(a *App) { a.configVersion++ },
		func(a *App) { a.services[0].Target = launchd.SystemTarget("Alpha") },
		func(a *App) { a.services[0].ConfigPath = "/changed" },
	} {
		f := launchd.NewFake()
		a := testModeApp(t, f, modeService{label: "Alpha"})
		a.current().ConfigPath = "/demo/config.toml"
		a.Update(editorDoneMsg{key: "user/Alpha", path: a.current().ConfigPath, wasModified: true})
		require.Equal(t, ModeConfirm, a.mode)
		change(a)
		a.Update(tea.KeyMsg{Type: tea.KeyEnter})
		require.Nil(t, a.serviceOperation)
		require.Empty(t, f.RestLog)
		require.True(t, a.toastErr)
	}
}
