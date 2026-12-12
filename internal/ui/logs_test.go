package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestLogsWindow(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	for i := range 1000 {
		a.logBuf = append(a.logBuf, fmt.Sprintf("line-%04d\x1b[31m\r中文\x1b[m%s", i, strings.Repeat("长", 70)))
	}
	for _, size := range [][2]int{{34, 12}, {60, 16}, {80, 24}, {120, 24}} {
		a.width, a.height = size[0], size[1]
		view := a.renderLogs()
		require.Equal(t, a.height, lipgloss.Height(view))
		require.LessOrEqual(t, lipgloss.Width(view), a.width)
		require.Contains(t, view, "line-0999")
		require.NotContains(t, view, "line-0000")
		require.NotContains(t, view, "\r")
		require.NotContains(t, view, "\x1b[31m")
	}
}

func TestLogsMissingSwitchKeepsSource(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	path := filepath.Join(t.TempDir(), "stderr")
	require.NoError(t, os.WriteFile(path, []byte("line\n"), 0600))
	a.current().StderrLog = path
	defer func() { a.exitLogs(); a.waitLogs() }()
	open := a.enterLogs()
	require.NotNil(t, open)
	a.Update(open())
	require.Equal(t, "stderr", a.logSource)
	_, cmd := a.Update(runeKey('f'))
	if cmd != nil {
		a.Update(cmd())
	}
	require.Equal(t, "stderr", a.logSource)
	require.Contains(t, a.renderLogs(), "stdout")
}

func TestLogsSwitchSessionsAndLateMessages(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"}, modeService{label: "Beta"})
	dir := t.TempDir()
	stdout, stderr := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	require.NoError(t, os.WriteFile(stdout, []byte("new\n"), 0600))
	require.NoError(t, os.WriteFile(stderr, []byte("old\n"), 0600))
	a.current().StdoutLog, a.current().StderrLog = stdout, stderr
	defer func() { a.exitLogs(); a.waitLogs() }()
	_, read := a.Update(a.enterLogs()())
	require.NotNil(t, read)
	first := a.activeLog
	a.logPaused = true
	a.logNew = 3
	a.logOffset = 5
	late := read()
	_, toggle := a.Update(runeKey('f'))
	require.Equal(t, "stderr", a.logSource)
	_, next := a.Update(toggle())
	require.NotNil(t, next)
	require.Equal(t, "stdout", a.logSource)
	require.ErrorIs(t, first.ctx.Err(), context.Canceled)
	require.False(t, a.logPaused)
	require.Zero(t, a.logOffset)
	require.Zero(t, a.logNew)
	_, cmd := a.Update(late)
	require.Nil(t, cmd)
	require.Empty(t, a.logBuf)
	current := next()
	_, cmd = a.Update(current)
	require.NotNil(t, cmd)
	require.Equal(t, []string{"new"}, a.logBuf)
	_, duplicate := a.Update(current)
	require.Nil(t, duplicate)
	a.exitLogs()
	_, cmd = a.Update(current)
	require.Nil(t, cmd)
	require.Empty(t, a.logBuf)

	a.selected = 1
	a.current().StdoutLog = stdout
	_, read = a.Update(a.enterLogs()())
	require.Equal(t, "stdout", a.logSource)
	require.NotNil(t, read)
	_, cmd = a.Update(late)
	require.Nil(t, cmd)
	require.Empty(t, a.logBuf)
	a.exitLogs()
	require.Nil(t, read())
	a.waitLogs()
}

func TestLogsPendingCandidateCanceledBeforeAndAfterStart(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	defer func() { a.exitLogs(); a.waitLogs() }()
	missing := a.enterLogs()
	require.True(t, missing().(toastMsg).err)
	path := filepath.Join(t.TempDir(), "log")
	require.NoError(t, os.WriteFile(path, []byte("hello\n"), 0600))
	a.current().StdoutLog, a.current().StderrLog = path, path
	open := a.enterLogs()
	a.exitLogs()
	_, cmd := a.Update(open())
	require.Nil(t, cmd)
	require.Equal(t, ModeMain, a.mode)
	_, read := a.Update(a.enterLogs()())
	require.NotNil(t, read)
	_, toggle := a.Update(runeKey('f'))
	late := toggle().(logOpenedMsg)
	a.Update(runeKey('f'))
	_, cmd = a.Update(late)
	require.Nil(t, cmd)
	require.Equal(t, "stderr", a.logSource)
	require.ErrorIs(t, late.stream.Err(), context.Canceled)
	_, toggle = a.Update(runeKey('f'))
	late = toggle().(logOpenedMsg)
	a.exitLogs()
	_, cmd = a.Update(late)
	require.Nil(t, cmd)
	require.Empty(t, a.logBuf)
	require.ErrorIs(t, late.stream.Err(), context.Canceled)
}

func TestLogsBatchAndHistory(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	a.width, a.height, a.mode = 80, 24, ModeLogs
	path := filepath.Join(t.TempDir(), "log")
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("hello\n", 200)), 0600))
	a.current().StderrLog = path
	defer func() { a.exitLogs(); a.waitLogs() }()
	_, read := a.Update(a.enterLogs()())
	batch := read().(logBatchMsg)
	require.Len(t, batch.lines, 64)
	a.Update(batch)
	for i := 64; i < 10000; i++ {
		a.appendLog(fmt.Sprintf("line-%04d", i))
	}
	require.Len(t, a.logBuf, 1000)
	require.Contains(t, a.renderLogs(), "line-9999")
	require.Contains(t, a.renderLogs(), "9000")
	a.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	require.True(t, a.logPaused)
	anchor := a.logBuf[a.logOffset]
	for i := 0; i < 16; i++ {
		a.appendLog("added")
	}
	require.Equal(t, anchor, a.logBuf[a.logOffset])
	require.Contains(t, a.renderLogs(), "+16")
	a.Update(tea.KeyMsg{Type: tea.KeyHome})
	a.appendLog("more")
	require.Zero(t, a.logOffset)
	a.Update(tea.KeyMsg{Type: tea.KeyEnd})
	require.False(t, a.logPaused)
	require.Zero(t, a.logNew)
	require.Contains(t, a.renderLogs(), "more")
	large := strings.Repeat("x", 1<<20)
	for range 6 {
		a.appendLog(large)
	}
	require.Len(t, a.logBuf, 4)
	require.Equal(t, 4<<20, a.logBytes)
}

func TestLogsFailedTailReportsError(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	defer func() { a.exitLogs(); a.waitLogs() }()
	dir := t.TempDir()
	path := filepath.Join(dir, "log")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tail"), []byte("#!/bin/sh\necho failure >&2\nexit 9\n"), 0700))
	t.Setenv("PATH", dir)
	a.current().StderrLog = path
	_, read := a.Update(a.enterLogs()())
	_, cmd := a.Update(read())
	require.Nil(t, cmd)
	require.Contains(t, a.renderLogs(), "failure")
}

func TestLogsFallbackAndFailedCandidateKeepReading(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	defer func() { a.exitLogs(); a.waitLogs() }()
	dir := t.TempDir()
	path := filepath.Join(dir, "stdout")
	require.NoError(t, os.WriteFile(path, []byte("kept\n"), 0600))
	a.current().StdoutLog = path
	a.current().StderrLog = filepath.Join(dir, "missing")
	_, fallback := a.Update(a.enterLogs()())
	require.NotNil(t, fallback)
	_, read := a.Update(fallback())
	require.NotNil(t, read)
	require.Equal(t, "stdout", a.logSource)
	current := a.activeLog
	_, toggle := a.Update(runeKey('f'))
	require.NotNil(t, toggle)
	a.Update(toggle())
	require.Same(t, current, a.activeLog)
	require.NoError(t, current.ctx.Err())
	require.Equal(t, "stdout", a.logSource)
	require.Contains(t, a.logErr, "stderr")
	_, next := a.Update(read())
	require.NotNil(t, next)
	require.Equal(t, []string{"kept"}, a.logBuf)
	require.NoError(t, os.WriteFile(a.current().StderrLog, nil, 0600))
	a.logPaused = true
	a.logNew = 15
	_, toggle = a.Update(runeKey('f'))
	t.Setenv("PATH", dir)
	a.Update(toggle())
	require.Same(t, current, a.activeLog)
	require.Contains(t, a.logErr, "start tail")
	require.True(t, a.logPaused)
	require.Equal(t, 15, a.logNew)
}

func TestLogsWaitingReaderStopsOnExit(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	path := filepath.Join(t.TempDir(), "log")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	a.current().StderrLog = path
	_, read := a.Update(a.enterLogs()())
	require.NotNil(t, read)
	result := make(chan tea.Msg, 1)
	go func() { result <- read() }()
	a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a.waitLogs()
	select {
	case msg := <-result:
		require.Nil(t, msg)
	case <-time.After(2 * time.Second):
		t.Fatal("reader stranded after closing the log page")
	}
	require.Nil(t, a.activeLog)
	require.Nil(t, a.pendingLog)
}

func TestLogsLongPathKeepsSwitchFailureVisible(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	defer func() { a.exitLogs(); a.waitLogs() }()
	dir := t.TempDir()
	a.current().StderrLog = filepath.Join(dir, "stderr")
	a.current().StdoutLog = filepath.Join(dir, strings.Repeat("missing-", 16)+"stdout")
	require.NoError(t, os.WriteFile(a.current().StderrLog, []byte("still following\n"), 0600))
	_, read := a.Update(a.enterLogs()())
	require.NotNil(t, read)
	active := a.activeLog
	_, switchLog := a.Update(runeKey('f'))
	require.NotNil(t, switchLog)
	failure := switchLog().(logOpenedMsg)
	require.ErrorIs(t, failure.err, os.ErrNotExist)
	a.Update(failure)
	require.Same(t, active, a.activeLog)
	require.Equal(t, "stderr", a.logSource)
	a.width, a.height = 80, 24
	require.Contains(t, a.renderLogs(), "stdout: no such file or directory")
	require.Contains(t, a.logErr, "open "+a.current().StdoutLog)
	a.width, a.height = 34, 12
	require.Contains(t, a.renderLogs(), "stdout: no such file")

	// A wrapped file error must keep the higher-level operation.
	_, switchLog = a.Update(runeKey('f'))
	failure = switchLog().(logOpenedMsg)
	failure.err = fmt.Errorf("start tail: %w", failure.err)
	a.Update(failure)
	require.Equal(t, "stdout: "+failure.err.Error(), a.logErr)
}
