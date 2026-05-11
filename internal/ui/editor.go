package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
)

type editorDoneMsg struct {
	path        string
	wasModified bool
	target      editorTarget // serviceConfig or svcctlConfig
	err         error
}

type editorTarget int

const (
	targetServiceConfig editorTarget = iota
	targetSvcctlConfig
)

func resolveEditor() string {
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	if _, err := exec.LookPath("vim"); err == nil {
		return "vim"
	}
	return "nano"
}

func (a *App) editServiceConfig() tea.Cmd {
	s := a.current()
	if s == nil || s.ConfigPath == "" {
		return func() tea.Msg {
			return toastMsg{text: "no config_path; set it in ~/.config/svcctl/config.toml", err: true}
		}
	}
	return a.runEditor(s.ConfigPath, targetServiceConfig)
}

func (a *App) editSvcctlConfig() tea.Cmd {
	return a.runEditor(a.cfgPath, targetSvcctlConfig)
}

func (a *App) runEditor(path string, target editorTarget) tea.Cmd {
	if path == "" {
		return func() tea.Msg { return toastMsg{text: "no path", err: true} }
	}
	info, statErr := os.Stat(path)
	var beforeMtime int64
	if statErr == nil {
		beforeMtime = info.ModTime().UnixNano()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return func() tea.Msg { return toastMsg{text: "stat: " + statErr.Error(), err: true} }
	}

	ed := resolveEditor()
	cmd := exec.Command(ed, path)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return editorDoneMsg{path: path, target: target, err: fmt.Errorf("editor: %w", err)}
		}
		info, err := os.Stat(path)
		if err != nil {
			return editorDoneMsg{path: path, target: target, err: err}
		}
		return editorDoneMsg{
			path:        path,
			target:      target,
			wasModified: info.ModTime().UnixNano() != beforeMtime,
		}
	})
}
