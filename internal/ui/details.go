package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
	"svcctl/internal/restore"
)

type detailDue struct {
	id, version uint64
	key         string
}

type metricsAndPreviewMsg struct {
	detailDue
	pid     int
	metrics *probe.ProcMetrics
	preview []string
	cache   previewCache
}

type summaryMsg struct {
	detailDue
	records []restore.Record
	err     error
}
type detailsState struct {
	waitingKey          string
	detailID, summaryID uint64
	detailCancel        context.CancelFunc
	summary             summaryMsg
	caches              map[string]previewCache
	delay               func(context.Context, time.Duration) bool
}

func (a *App) clearDetails() {
	a.waitingKey = ""
	a.detailID++
	if a.detailCancel != nil {
		a.detailCancel()
		a.detailCancel = nil
	}
}
func waitForMove(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (a *App) selectionChanged() tea.Cmd {
	a.pendingSelection = ""
	a.clearDetails()
	a.summary = summaryMsg{}
	s := a.current()
	if s == nil {
		return nil
	}
	a.waitingKey = serviceKey(s)
	due := detailDue{id: a.detailID, version: a.configVersion, key: serviceKey(s)}
	ctx, cancel := context.WithCancel(a.ctx)
	a.detailCancel = cancel
	delay := a.delay
	if delay == nil {
		delay = waitForMove
	}
	return func() tea.Msg {
		defer cancel()
		if delay(ctx, 100*time.Millisecond) {
			return due
		}
		return nil
	}
}

func (a *App) readSummary() tea.Cmd {
	a.summaryID++
	s := a.current()
	if s == nil {
		a.summary = summaryMsg{}
		return nil
	}
	msg := summaryMsg{detailDue: detailDue{id: a.summaryID, version: a.configVersion, key: serviceKey(s)}}
	store := a.restoreStore
	targets := []launchd.Target{s.Target.WithDefaultLabel(s.Label)}
	if s.Missing {
		targets = []launchd.Target{launchd.UserTarget(s.Label), launchd.SystemTarget(s.Label)}
	}
	return a.jobs.command(func() tea.Msg {
		for _, target := range targets {
			r, ok, err := store.Get(target)
			if err != nil {
				msg.err = err
				break
			}
			if ok {
				msg.records = append(msg.records, r)
			}
		}
		return msg
	})
}

func (a *App) fetchMetricsAndPreview() tea.Cmd {
	a.clearDetails()
	s := a.current()
	if !s.Operable() {
		return a.readSummary()
	}
	key := serviceKey(s)
	m := metricsAndPreviewMsg{cache: a.caches[key], detailDue: detailDue{id: a.detailID, version: a.configVersion, key: key}, pid: a.pidFor(key)}
	stderr, stdout, lines := s.StderrLog, s.StdoutLog, a.cfg.LogPreviewLines
	ctx, cancel := context.WithCancel(a.ctx)
	a.detailCancel = cancel
	work := a.jobs.command(func() tea.Msg {
		defer cancel()
		if ctx.Err() != nil {
			return nil
		}
		if m.pid > 0 {
			m.metrics, _ = probe.MetricsContext(ctx, m.pid)
		}
		if ctx.Err() != nil {
			return nil
		}
		m.preview = m.cache.read(stderr, stdout, lines)
		return m
	})
	if a.summary.key != key || a.summary.version != a.configVersion {
		return tea.Batch(work, a.readSummary())
	}
	return work
}
func (a *App) acceptDetails(m metricsAndPreviewMsg) {
	if m.id != a.detailID || m.version != a.configVersion || m.key != serviceKey(a.current()) || m.pid != a.pidFor(m.key) {
		return
	}
	if m.metrics == nil {
		delete(a.metricsByKey, m.key)
	} else {
		a.metricsByKey[m.key] = m.metrics
	}
	if a.caches == nil {
		a.caches = make(map[string]previewCache)
	}
	a.caches[m.key] = m.cache
	a.previewByKey[m.key] = m.preview
}
