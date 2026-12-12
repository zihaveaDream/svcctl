package ui

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type editorDoneMsg struct {
	editID      uint64
	key         string
	version     uint64
	display     string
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
	a.editID++
	m := editorReadyMsg{editorDoneMsg: editorDoneMsg{editID: a.editID, path: path, target: target, version: a.configVersion}}
	if s := a.current(); s != nil {
		m.key, m.display = serviceKey(s), s.Display
	}
	return func() tea.Msg {
		digest, err := fileDigest(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			m.err = err
			return m.editorDoneMsg
		}
		m.before = digest
		return m
	}
}

type editorReadyMsg struct {
	editorDoneMsg
	before string
}

func fileDigest(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return "", err
	}
	return string(hash.Sum(nil)), nil
}

func (m editorReadyMsg) open() tea.Cmd {
	return tea.ExecProcess(exec.Command(resolveEditor(), m.path), func(err error) tea.Msg {
		result := m.editorDoneMsg
		if err != nil {
			result.err = fmt.Errorf("editor: %w", err)
			return result
		}
		after, err := fileDigest(m.path)
		result.err = err
		result.wasModified = err == nil && after != m.before
		return result
	})
}

func (a *App) editMatches(m editorDoneMsg) bool {
	s := a.current()
	return s.Operable() && m.key == serviceKey(s) && m.version == a.configVersion && m.path != "" && s.ConfigPath == m.path
}
func (a *App) staleEdit() tea.Cmd {
	return a.setToast(a.tr("服务或配置路径已变化，已取消重启", "Service or config path changed. Restart cancelled."), true)
}
func (a *App) renderConfirmation() string {
	m := a.confirmation
	width := a.width - styleApp.GetHorizontalFrameSize()
	if width <= 0 {
		width = 100
	}
	name := m.display
	if name == "" && a.current() != nil {
		name = a.current().Display
	}
	lines := []string{a.tr("配置已修改", "Config changed"), truncate(cleanProxyText(name), width)}
	hints := []string{a.tr("y / Y / Enter 重启", "y / Y / Enter restart"), a.tr("n / N / Esc / q 跳过", "n / N / Esc / q skip")}
	budget := max(2, a.height-styleApp.GetVerticalFrameSize()-len(hints)-len(lines))
	if a.height <= 0 {
		budget = 100
	}
	key := strings.Split(ansi.Hardwrap(cleanProxyText(m.key), width, true), "\n")
	cleanPath := cleanProxyText(m.path)
	dir, base := filepath.Split(cleanPath)
	if ansi.StringWidth(cleanPath) > width && ansi.StringWidth(base) <= width {
		cleanPath = dir + "\n" + base
	}
	path := strings.Split(ansi.Hardwrap(cleanPath, width, true), "\n")
	// Count actual wrapped rows, not bytes or an estimated glyph width. Keep
	// the domain at the top and the filename at the bottom when space is scarce.
	bounded := func(rows []string, n int) []string {
		if len(rows) <= n {
			return rows
		}
		if n == 1 {
			return []string{truncate(strings.Join(rows, ""), width)}
		}
		return append(append(rows[:n-2:n-2], "…"), rows[len(rows)-1])
	}
	key = bounded(key, min(len(key), max(1, budget-min(len(path), budget/2))))
	lines = append(lines, key...)
	lines = append(lines, bounded(path, budget-len(key))...)
	lines = append(lines, hints...)
	return a.renderFrame(strings.Join(lines, "\n"))
}
