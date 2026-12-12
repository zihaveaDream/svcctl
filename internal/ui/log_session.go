package ui

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/logtail"
)

// Every candidate gets a new identity, even when reopening the same path.
type logIdentity struct {
	id          uint64
	key, source string
}

type logSession struct {
	logIdentity
	ctx    context.Context
	cancel context.CancelFunc
	stream *logtail.Stream
}

type logMessage interface{ applyLog(*App) tea.Cmd }

type logOpenedMsg struct {
	logSession
	fallback bool
	err      error
}

type logBatchMsg struct {
	logIdentity
	number uint64
	lines  []string
	closed bool
	err    error
}

// A command scheduled before exit may not have started when Close is called.
// Register only live commands, and serialize registration with shutdown.
type logWorkers struct {
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

func (w *logWorkers) start(ctx context.Context, path string) (*logtail.Stream, error) {
	w.mu.Lock()
	if w.closed || ctx.Err() != nil {
		w.mu.Unlock()
		return nil, context.Canceled
	}
	w.wg.Add(1)
	w.mu.Unlock()
	stream, err := logtail.Open(ctx, path, 200)
	if err != nil {
		w.wg.Done()
		return nil, err
	}
	go func() { <-stream.Done; w.wg.Done() }()
	return stream, nil
}

// Only called after exiting the event loop. Normal log navigation never blocks.
func (a *App) waitLogs() {
	if w := a.logWorkers; w != nil {
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
		w.wg.Wait()
	}
}

func (a *App) openLog(source string, fallback bool) tea.Cmd {
	if a.pendingLog != nil {
		a.pendingLog.cancel()
		a.pendingLog = nil
	}
	a.logErr = ""
	if a.activeLog != nil && source == a.activeLog.source {
		return nil
	}
	path := a.logStderr
	if source == "stdout" {
		path = a.logStdout
	}
	if path == "" {
		a.logErr = source + ": " + a.tr("未配置日志路径", "no log path")
		return nil
	}
	a.logSequence++
	ctx, cancel := context.WithCancel(context.Background())
	session := logSession{logIdentity: logIdentity{id: a.logSequence, key: a.logKey, source: source}, ctx: ctx, cancel: cancel}
	a.pendingLog = &session
	if a.logWorkers == nil {
		a.logWorkers = &logWorkers{}
	}
	workers := a.logWorkers
	return func() tea.Msg {
		stream, err := workers.start(ctx, path)
		message := logOpenedMsg{logSession: session, fallback: fallback, err: err}
		message.stream = stream
		return message
	}
}

// Put the reason before long paths. Only reorder direct file errors so a
// wrapped failure keeps the operation that produced it (e.g. start tail).
func logFailure(source string, err error) string {
	if pathErr, ok := err.(*os.PathError); ok {
		return source + ": " + pathErr.Err.Error() + " · " + pathErr.Op + " " + pathErr.Path
	}
	return source + ": " + err.Error()
}

func (m logOpenedMsg) applyLog(a *App) tea.Cmd {
	if a.mode != ModeLogs || a.pendingLog == nil || a.pendingLog.logIdentity != m.logIdentity {
		if a.activeLog == nil || a.activeLog.logIdentity != m.logIdentity {
			m.cancel()
		}
		return nil
	}
	a.pendingLog = nil
	if m.err != nil {
		m.cancel()
		if m.fallback && errors.Is(m.err, os.ErrNotExist) && a.logStdout != "" {
			return a.openLog("stdout", false)
		}
		if a.logSource == "" {
			a.logSource = m.source
		}
		a.logErr = logFailure(m.source, m.err)
		return nil
	}
	if a.activeLog != nil {
		a.activeLog.cancel()
	}
	a.logSource = m.source
	a.activeLog = &m.logSession
	a.logRead = 0
	a.logErr = ""
	a.clearLogBuffer()
	return a.readLogBatch()
}

func (a *App) readLogBatch() tea.Cmd {
	a.logRead++
	serial := a.logRead
	session := *a.activeLog
	return func() tea.Msg {
		m := logBatchMsg{logIdentity: session.logIdentity, number: serial}
		var timer *time.Timer
		var elapsed <-chan time.Time
		batchBytes := 0
		for len(m.lines) < 64 && batchBytes < logByteLimit {
			select {
			case <-session.ctx.Done():
				return nil
			case <-elapsed:
				return m
			case line, ok := <-session.stream.Lines:
				if session.ctx.Err() != nil {
					return nil
				}
				if !ok {
					m.closed = true
					m.err = session.stream.Err()
					return m
				}
				if timer == nil {
					timer = time.NewTimer(33 * time.Millisecond)
					defer timer.Stop()
					elapsed = timer.C
				}
				m.lines = append(m.lines, line)
				batchBytes += len(line)
			}
		}
		return m
	}
}

func (m logBatchMsg) applyLog(a *App) tea.Cmd {
	if a.mode != ModeLogs || a.activeLog == nil || m.logIdentity != a.activeLog.logIdentity || m.number != a.logRead {
		return nil
	}
	for _, line := range m.lines {
		a.appendLog(line)
	}
	if m.closed {
		a.activeLog.cancel()
		a.activeLog = nil
		if m.err != nil {
			a.logErr = logFailure(m.source, m.err)
		} else {
			a.logErr = a.tr("日志跟踪已结束", "Log stream closed")
		}
		return nil
	}
	return a.readLogBatch()
}
