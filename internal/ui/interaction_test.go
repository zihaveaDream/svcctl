package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
	"svcctl/internal/probe"
	"svcctl/internal/restore"
)

func TestServiceLoadedSourceDiffers(t *testing.T) {
	for _, action := range []rune{'s', 'r', 'R'} {
		t.Run(string(action), func(t *testing.T) {
			a, _ := scannedApp(t, "org.example.duplicate")
			s := a.current()
			expected := s.PlistPath
			binDir := t.TempDir()
			actual := filepath.Join(binDir, "actual.plist")
			p, err := os.ReadFile(expected)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(actual, p, 0600))
			script := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in\nprint-disabled) echo 'disabled services = {}';;\nprint) echo 'path = %s';echo 'state = running';echo 'pid = 150';;\n*) echo \"$*\" >> \"$TRACE\";;\nesac\n", actual)
			log := filepath.Join(binDir, "trace")
			require.NoError(t, os.WriteFile(filepath.Join(binDir, "launchctl"), []byte(script), 0700))
			t.Setenv("PATH", binDir)
			t.Setenv("TRACE", log)
			a.controller = launchd.New()
			if action == 'R' {
				require.NoError(t, a.restoreStore.Put(restore.Record{Target: s.Target, PlistPath: expected, WasEnabled: true, WasRunning: true}))
			}
			a.Update(runeKey('c'))
			_, cmd := a.Update(runeKey(action))
			require.NotNil(t, cmd)
			a.Update(cmd())
			changes, _ := os.ReadFile(log)
			rec, ok, err := a.restoreStore.Get(s.Target)
			require.NoError(t, err)
			t.Logf("expected=%s actual=%s changes=%q record=%v savedPath=%q toast=%s", expected, actual, changes, ok, rec.PlistPath, a.toast)
			require.Empty(t, changes)
			require.Equal(t, action == 'R', ok)
			require.True(t, a.toastErr)
		})
	}
}

func TestServicePortsErrorDoesNotLeaveOldLive(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha", pid: 123})
	k := serviceKey(a.current())
	a.portsByKey[k] = []int{33888}
	a.cmdProbePorts()
	a.Update(portsMsg{key: k, runID: a.portProbeRunID, version: a.configVersion, pid: 123, err: errors.New("lsof failed")})
	require.Empty(t, a.portsByKey[k])
}
func TestLifecycleEditThenLogs(t *testing.T) {
	a, _ := scannedApp(t, "first")
	s := a.current()
	s.ConfigPath = filepath.Join(t.TempDir(), "config")
	s.StderrLog = filepath.Join(t.TempDir(), "log")
	for _, p := range []string{s.ConfigPath, s.StderrLog} {
		require.NoError(t, os.WriteFile(p, []byte("initial\n"), 0600))
	}
	a.Update(runeKey('c'))
	_, prep := a.Update(runeKey('e'))
	_, logs := a.Update(runeKey('l'))
	require.NotNil(t, logs)
	a.Update(logs())
	require.NotNil(t, a.activeLog)
	ctx := a.activeLog.ctx
	ready := prep().(editorReadyMsg)
	_, ed := a.Update(ready)
	require.Nil(t, ed)
	done := ready.editorDoneMsg
	done.wasModified = true
	a.Update(done)
	require.Equal(t, ModeLogs, a.mode)
	require.NoError(t, ctx.Err())
}
func TestLifecyclePollDuringMoves(t *testing.T) {
	a, _ := scannedApp(t, "first", "second", "third")
	a.delay = func(ctx context.Context, d time.Duration) bool { return ctx.Err() == nil }
	a.Update(a.requestStatusRefresh(false)())
	a.Update(a.readSummary()())
	_, wait := a.Update(runeKey('j'))
	require.NotNil(t, wait)
	_, cmd := a.Update(a.requestStatusRefresh(false)())
	require.Nil(t, cmd)
	_, fetch := a.Update(wait())
	require.NotNil(t, fetch)
}
func TestLifecycleCancelBlockedSave(t *testing.T) {
	a, f := scannedApp(t, "first")
	s := a.current()
	store := a.restoreStore
	old := restore.Record{Target: s.Target, PlistPath: s.PlistPath, WasRunning: true, WasEnabled: false}
	require.NoError(t, store.Put(old))
	fl, err := os.OpenFile(store.Path+".lock", os.O_RDWR, 0600)
	require.NoError(t, err)
	defer fl.Close()
	require.NoError(t, syscall.Flock(int(fl.Fd()), syscall.LOCK_EX))
	enabled := make(chan struct{}, 1)
	f.Before = func(step string, t launchd.Target) error {
		if step == "is-enabled" {
			enabled <- struct{}{}
		}
		return nil
	}
	cmd := a.cmdStop()
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case <-enabled:
	case <-time.After(2 * time.Second):
		t.Fatal("never queried")
	}
	select {
	case <-done:
		t.Fatal("save not blocked")
	case <-time.After(100 * time.Millisecond):
	}
	closed := make(chan struct{})
	go func() { a.Close(); close(closed) }()
	<-a.ctx.Done()
	select {
	case <-closed:
	case <-time.After(250 * time.Millisecond):
		t.Error("Close blocked by global store lock")
	}
	require.NoError(t, syscall.Flock(int(fl.Fd()), syscall.LOCK_UN))
	<-closed
	msg := (<-done).(serviceOperationMsg)
	require.Empty(t, f.StopLog)
	require.ErrorIs(t, msg.change.err, context.Canceled)
	got, ok, err := store.Get(s.Target)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, old.LaunchdRecord(), got.LaunchdRecord())
}
func TestInteractionDisplay(t *testing.T) {
	orig := lipgloss.ColorProfile()
	defer lipgloss.SetColorProfile(orig)
	lipgloss.SetColorProfile(termenv.ANSI256)
	s := make([]modeService, 100)
	for i := range s {
		s[i].label = fmt.Sprintf("org.demo.%03d", i)
		s[i].pid = 123456
	}
	a := testModeApp(t, launchd.NewFake(), s...)
	defer a.Close()
	a.selected = 99
	a.current().Display = "末" + strings.Repeat("高度", 30)
	a.lastProxy[serviceKey(a.current())] = &probe.ProxyTestResult{IP: "2001:db8::1", Google: &probe.CurlResult{HTTPCode: 204}}
	a.current().Description = strings.Repeat("长描述", 70)
	a.toast, a.toastErr = "error", true
	a.filter = "demo"
	a.clampSelectionToVisible()
	a.confirmation = editorDoneMsg{display: "A" + strings.Repeat("长", 125), key: "user/org.demo.099", path: "/home/demo/" + strings.Repeat("长", 40) + "/test.conf"}
	for _, size := range [][2]int{{34, 12}, {60, 16}, {80, 24}, {120, 24}} {
		a.width, a.height = size[0], size[1]
		for _, lang := range []string{"en", "zh"} {
			a.cfg.Language = lang
			for _, mode := range []Mode{ModeMain, ModeHelp, ModeConfirm, ModeProxy, ModePower, ModeLogs} {
				a.mode = mode
				for _, keymode := range []KeyMode{KeyModeNormal, KeyModeJump, KeyModeControl} {
					a.keyMode = keymode
					v := a.View()
					if lipgloss.Width(v) > a.width || lipgloss.Height(v) > a.height {
						t.Errorf("lang=%s mode=%d key=%d want=%v got=%dx%d\n%s", lang, mode, keymode, size, lipgloss.Width(v), lipgloss.Height(v), ansi.Strip(v))
						break
					}
					if mode == ModeConfirm && !strings.Contains(ansi.Strip(v), "test.conf") {
						t.Errorf("conf truncated %v/%s:\n%s", size, lang, ansi.Strip(v))
						break
					}
				}
			}
		}
	}
}
func TestInteractionSearchHint(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "demo"})
	a.width, a.height = 80, 24
	a.Update(runeKey('f'))
	a.Update(runeKey('/'))
	v := a.View()
	if strings.Contains(v, "name sort") || strings.Contains(v, "PID sort") {
		t.Errorf("footer suggests n/p while searching\n%s", v)
	}
}
func TestInteractionLogResize(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "demo"})
	a.mode = ModeLogs
	a.width, a.height = 34, 12
	for i := 0; i < 15; i++ {
		a.appendLog(fmt.Sprintf("line %d", i))
	}
	a.Update(runeKey('k'))
	if !a.logPaused {
		t.Fatal("failed to pause")
	}
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if a.logPaused && a.logStart()+a.logBodyHeight() >= len(a.logBuf) {
		t.Errorf("paused despite viewing newest line after resize\n%s", a.View())
	}
}
func TestInteractionPortSequence(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "demo", pid: 222})
	defer a.Close()
	a.keyMode = KeyModeControl
	a.Update(runeKey('p'))
	key := serviceKey(a.current())
	old := portsMsg{key: key, pid: 222, runID: a.portProbeRunID, version: a.configVersion, ports: []int{1080}}
	a.Update(runeKey('t'))
	newer := proxyTestMsg{key: key, pid: 222, runID: a.proxyRunID, version: a.configVersion, ports: []int{8080}, livePorts: true, result: &probe.ProxyTestResult{IP: "203.0.113.1"}}
	a.Update(newer)
	a.Update(old)
	if fmt.Sprint(a.portsByKey[key]) != "[8080]" {
		t.Errorf("proxy ports %v main live ports %v", a.proxyPorts, a.portsByKey[key])
	}
}
func TestInteractionEmptyLiveProxy(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "demo", pid: 222})
	defer a.Close()
	key := serviceKey(a.current())
	a.portsByKey[key] = []int{1080}
	a.keyMode = KeyModeControl
	a.Update(runeKey('t'))
	a.Update(proxyTestMsg{key: key, pid: 222, runID: a.proxyRunID, version: a.configVersion, ports: []int{8080}, livePorts: false, note: "No live TCP listeners found for selected service; using this service's configured ports", result: &probe.ProxyTestResult{}})
	if len(a.portsByKey[key]) > 0 {
		t.Errorf("old live ports survived new empty lookup: %v", a.portsByKey[key])
	}
}
func TestInteractionSearchSelectionFallback(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "A"}, modeService{label: "B"})
	a.width, a.height = 80, 24
	a.services[0].Registered = false
	a.showUnregistered = false
	a.clampSelectionToVisible()
	a.Update(runeKey('f'))
	a.Update(runeKey('/'))
	a.Update(runeKey('A'))
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	a.Update(runeKey('q'))
	a.Update(runeKey('H'))
	if a.current() == nil || a.current().Label != "A" {
		t.Error(a.View())
	}
}
