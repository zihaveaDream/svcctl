package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/discover"
	"svcctl/internal/launchd"
)

type sample struct {
	version, seq uint64
	at           time.Time
}

type refreshState struct {
	pendingSelection                     string
	seq, reloadID, tickID                uint64
	last                                 map[string]uint64
	targets                              map[string]launchd.Target
	pendingRefresh                       bool
	cancelPoll, cancelTick, cancelReload context.CancelFunc
}

func (a *App) initTargets() {
	a.targets = make(map[string]launchd.Target, len(a.services))
	a.last = make(map[string]uint64, len(a.services))
	for _, svc := range a.services {
		a.targets[serviceKey(svc)] = svc.Target.WithDefaultLabel(svc.Label)
	}
}

func (a *App) sample() sample {
	a.seq++
	return sample{version: a.configVersion, seq: a.seq, at: time.Now()}
}

func (a *App) tick() tea.Cmd {
	if a.cancelTick != nil {
		a.cancelTick()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancelTick = cancel
	a.tickID++
	tick := tickMsg{id: a.tickID, version: a.configVersion}
	d := a.cfg.RefreshInterval
	return func() tea.Msg {
		defer cancel()
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			return tick
		}
	}
}

func (a *App) requestStatusRefresh(force bool) tea.Cmd {
	if a.statusRefreshing {
		if force {
			a.pendingRefresh = true
			a.cancelPoll()
		}
		return nil
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancelPoll = cancel
	a.statusRefreshing = true
	a.statusRunID++
	batch := statusBatchMsg{runID: a.statusRunID, sample: a.sample(), statuses: make(map[string]*launchd.Status, len(a.services))}
	targets := make([]launchd.Target, 0, len(a.services))
	for _, s := range a.services {
		t := s.Target.WithDefaultLabel(s.Label)
		if !s.Operable() {
			batch.statuses[t.Key()] = &launchd.Status{Target: t, Label: t.Label, State: launchd.StateInvalid}
			continue
		}
		if a.serviceOperation == nil || a.serviceOperation.key != t.Key() {
			targets = append(targets, t)
		}
	}
	c := launchd.WithContext(ctx, a.controller)
	return a.jobs.command(func() tea.Msg {
		defer cancel()
		if ctx.Err() == nil {
			for key, st := range launchd.Snapshot(c, targets) {
				batch.statuses[key] = st
			}
		}
		return batch
	})
}

func (a *App) acceptBatch(m statusBatchMsg) tea.Cmd {
	if m.runID != a.statusRunID || !a.statusRefreshing {
		return nil
	}
	a.statusRefreshing = false
	if a.pendingRefresh {
		a.pendingRefresh = false
		return a.requestStatusRefresh(false)
	}
	if m.version != a.configVersion {
		return nil
	}
	for key, st := range m.statuses {
		a.applyStatus(key, m.sample, st)
	}
	if a.pendingSelection != "" {
		a.selectKey(a.pendingSelection)
		a.pendingSelection = ""
	}
	return a.afterStatus()
}

func (a *App) applyStatus(key string, stamp sample, st *launchd.Status) bool {
	t, ok := a.targets[key]
	if !ok || st == nil || st.Target != t || stamp.version != a.configVersion || stamp.seq <= a.last[key] || (a.serviceOperation != nil && a.serviceOperation.key == key) {
		return false
	}
	before := a.statuses[key]
	if a.pidFor(key) != st.PID || before != nil && before.State != st.State && st.State != launchd.StateRunning {
		delete(a.metricsByKey, key)
		delete(a.portsByKey, key)
		delete(a.lastProxy, key)
		if a.portProbeKey == key {
			a.cancelPortProbe()
			if a.serviceOperation == nil && a.toastPending {
				a.toastPending = false
				a.toast = ""
			}
		}
		if a.proxyServiceKey == key {
			a.cancelProxyTest()
			a.proxyPorts = nil
			a.proxyNote = a.tr("进程已变化，请重新测试", "Process changed. Retry the test.")
		}
	}
	a.last[key] = stamp.seq
	a.statuses[key] = st
	a.statusUpdatedAt[key] = stamp.at
	if st.Known() == nil {
		delete(a.uncertain, key)
	}
	return true
}

func (a *App) afterStatus() tea.Cmd {
	if a.filter != "" {
		a.clampSelectionToVisible()
	}
	if a.sortField == SortPID {
		a.sortServices()
	}
	if a.mode != ModeMain || a.waitingKey != "" && a.waitingKey == serviceKey(a.current()) {
		return nil
	}
	return a.fetchMetricsAndPreview()
}

func (a *App) reloadConfig() tea.Cmd {
	a.reloadID++
	if a.cancelReload != nil {
		a.cancelReload()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancelReload = cancel
	id, path := a.reloadID, a.cfgPath
	return a.jobs.command(func() tea.Msg {
		defer cancel()
		if ctx.Err() != nil {
			return nil
		}
		cfg, services, err := discover.Load(path)
		if ctx.Err() != nil {
			return nil
		}
		return configReloadedMsg{runID: id, cfg: cfg, services: services, err: err}
	})
}

func (a *App) acceptConfig(m configReloadedMsg) tea.Cmd {
	if m.runID != a.reloadID {
		return nil
	}
	if m.err != nil {
		text := a.tr("重载失败，保留原配置", "Reload failed, keeping previous config") + " · " + m.err.Error()
		return func() tea.Msg { return toastMsg{text: text, err: true} }
	}
	selected := serviceKey(a.current())
	if selected == "" {
		selected = a.pendingSelection
	}
	a.configVersion++
	a.cfg, a.services = m.cfg, m.services
	a.initTargets()
	a.cancelPortProbe()
	a.cancelProxyTest()
	if a.mode == ModeLogs {
		a.exitLogs()
	}
	if a.mode == ModeProxy {
		a.mode = ModeMain
	}
	a.showUnregistered = m.cfg.ShowUnregistered
	clear(a.statuses)
	clear(a.statusUpdatedAt)
	clear(a.metricsByKey)
	clear(a.portsByKey)
	clear(a.caches)
	clear(a.previewByKey)
	clear(a.lastProxy)
	a.clearDetails()
	a.pendingSelection = selected
	a.selectKey(selected)
	a.sortServices()
	a.helpOffset, a.lastJumpInitial = 0, 0
	return tea.Batch(a.tick(), a.requestStatusRefresh(true), a.setToast(a.tr("配置已重新加载", "Config reloaded"), false))
}
