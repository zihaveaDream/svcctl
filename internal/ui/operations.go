package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/restore"
)

type operation string

const (
	start        operation = "start"
	stop         operation = "stop"
	enable       operation = "enable"
	disable      operation = "disable"
	disableStop  operation = "disable+stop"
	restart      operation = "restart"
	recoverState operation = "restore"
)

var operationLabels = map[operation]struct{ zh, en, doneZH, doneEN string }{
	start:        {"正在启动", "Starting", "已启动", "Started"},
	stop:         {"正在停止", "Stopping", "已停止", "Stopped"},
	enable:       {"正在启用", "Enabling", "已启用", "Enabled"},
	disable:      {"正在禁用", "Disabling", "已禁用", "Disabled"},
	disableStop:  {"正在禁用并停止", "Disabling and stopping", "已禁用并停止", "Disabled and stopped"},
	restart:      {"正在重启", "Restarting", "已重启", "Restarted"},
	recoverState: {"正在恢复", "Restoring", "已恢复", "Restored"},
}

func (a *App) cmdStart() tea.Cmd          { return a.beginServiceOperation(start) }
func (a *App) cmdStop() tea.Cmd           { return a.beginServiceOperation(stop) }
func (a *App) cmdEnable() tea.Cmd         { return a.beginServiceOperation(enable) }
func (a *App) cmdDisable() tea.Cmd        { return a.beginServiceOperation(disable) }
func (a *App) cmdDisableAndStop() tea.Cmd { return a.beginServiceOperation(disableStop) }
func (a *App) cmdRestart() tea.Cmd        { return a.beginServiceOperation(restart) }
func (a *App) cmdRestore() tea.Cmd        { return a.beginServiceOperation(recoverState) }

type changeResult struct {
	action           operation
	display, step    string
	completed        []string
	err              error
	status           *launchd.Status
	saved, attempted bool
	outcome          string
}

func (a *App) beginServiceOperation(action operation) tea.Cmd {
	if a.serviceOperation != nil {
		a.setPendingToast(a.serviceOperation.pending)
		return nil
	}
	svc := a.current()
	if !svc.Operable() {
		return func() tea.Msg { return toastMsg{text: "no service selected", err: true} }
	}
	target, path := svc.Target.WithDefaultLabel(svc.Label), svc.PlistPath
	key := target.Key()
	if a.uncertain[key] {
		text := a.tr("上次操作结果未知，等待复查", "Previous result unknown, waiting for verification")
		return func() tea.Msg { return toastMsg{text: text, err: true} }
	}
	info := operationLabels[action]
	status := a.tr(info.zh, info.en)
	display := svc.Display
	pending := status + " " + display + "…"
	if target.Domain == launchd.DomainSystem {
		pending = a.tr("等待管理员授权", "Waiting for authorization") + " · " + status + " " + key
	}
	if svc.Ambiguous {
		pending += " · " + key + " · " + path
	}
	a.serviceOperationRunID++
	id := a.serviceOperationRunID
	a.serviceOperation = &activeServiceOperation{runID: id, key: key, display: display, status: status + "…", pending: pending}
	a.setPendingToast(pending)
	stamp := a.sample()
	a.last[key] = stamp.seq
	delete(a.statusUpdatedAt, key)
	ctx, controller, store, lang := a.ctx, a.controller, a.restoreStore, a.cfg.Language
	return a.jobs.command(func() tea.Msg {
		result := changeResult{action: action, display: display}
		result.err = result.execute(ctx, controller, store, target, path)
		return serviceOperationMsg{runID: id, key: key, target: target, sample: stamp, change: result, result: result.message(lang)}
	})
}

func (r *changeResult) execute(ctx context.Context, c launchd.Controller, store *restore.Store, t launchd.Target, path string) error {
	r.step = "lock"
	unlock, err := store.LockTarget(t)
	if err != nil {
		return err
	}
	defer unlock()
	if err = ctx.Err(); err != nil {
		return err
	}
	c = launchd.WithContext(ctx, c)
	if r.action == recoverState {
		r.step = "load"
		rec, ok, err := store.Get(t)
		if err != nil {
			return err
		}
		if !ok {
			r.step = "missing"
			return errors.New(t.Key())
		}
		if rec.Target != t || rec.PlistPath != path || path == "" {
			r.step = "mismatch"
			return fmt.Errorf("%s: %q / %q", t.Key(), rec.PlistPath, path)
		}
		r.step = "source"
		if err := discover.ValidateSource(t, path); err != nil {
			return err
		}
		r.saved = true
		r.status, err = launchd.RestoreVerified(ctx, c, rec.LaunchdRecord())
		if err != nil {
			var detail *launchd.RestoreError
			if errors.As(err, &detail) {
				r.step, r.completed = detail.Step, detail.Completed
				r.attempted = r.step != "preflight"
				return detail.Err
			}
			return err
		}
		r.step = "cleanup"
		deleted, err := store.DeleteIfUnchangedContext(ctx, rec)
		if err != nil {
			return err
		}
		if !deleted {
			r.step = "changed"
			return errors.New(t.Key())
		}
		return nil
	}
	r.step = "source"
	if err := discover.ValidateSource(t, path); err != nil {
		return err
	}
	r.step = "preflight"
	before := launchd.Query(c, t)
	if err := before.CheckSource(path); err != nil {
		r.status = before
		return err
	}
	if r.action != restart {
		if err := before.Known(); err != nil {
			r.status = before
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		r.step = "save"
		if err := store.PutContext(ctx, restore.Record{Target: t, PlistPath: path, WasRunning: before.State == launchd.StateRunning, WasEnabled: before.Enabled}); err != nil {
			return err
		}
		r.saved = true
	}
	steps := []operation{r.action}
	switch r.action {
	case start:
		steps = []operation{enable, start}
	case disableStop:
		steps = []operation{disable, stop}
	}
	for _, step := range steps {
		r.step = string(step)
		if err = ctx.Err(); err != nil {
			break
		}
		r.attempted = true
		switch step {
		case enable:
			err = c.Enable(t)
		case disable:
			err = c.Disable(t)
		case start:
			err = c.Start(t, path)
		case stop:
			err = c.Stop(t)
		case restart:
			err = c.Restart(t)
		}
		if err != nil {
			break
		}
		r.completed = append(r.completed, string(step))
	}
	// A cancelled authorization can race a successful change. Verify once using
	// a fresh bounded context, keeping the target lock until the read finishes.
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	r.status = launchd.Query(launchd.WithContext(readCtx, c), t)
	if err != nil {
		return err
	}
	r.step = "verify"
	st := r.status
	if err = st.CheckSource(path); err != nil {
		return err
	}
	if err = st.Known(); err != nil {
		return err
	}
	switch r.action {
	case enable, start:
		if !st.Enabled {
			return fmt.Errorf("%s: enabled=false", t.Key())
		}
	case disable, disableStop:
		if st.Enabled {
			return fmt.Errorf("%s: enabled=true", t.Key())
		}
	}
	switch r.action {
	case stop, disableStop:
		if st.State == launchd.StateRunning || st.Loaded {
			return fmt.Errorf("%s: state=%s loaded=%t", t.Key(), st.State, st.Loaded)
		}
	case start, restart:
		if st.State != launchd.StateRunning {
			switch {
			case st.ExitKnown:
				r.outcome = "exited"
			case st.Loaded:
				r.outcome = "waiting"
			default:
				r.outcome = "submitted"
			}
		}
	}
	return nil
}

func (a *App) finishOperation(m serviceOperationMsg) tea.Cmd {
	op := a.serviceOperation
	if op == nil || m.runID != op.runID || m.key != op.key {
		return nil
	}
	a.serviceOperation = nil
	r := m.change
	if r.attempted && r.status.Known() != nil {
		a.uncertain[m.key] = true
	}
	var next tea.Cmd
	if m.version == a.configVersion {
		// Advance beyond all polls that started while the target was busy.
		stamp := a.sample()
		stamp.at = m.at
		if r.status != nil && a.applyStatus(m.key, stamp, r.status) {
			next = a.afterStatus()
		} else {
			a.last[m.key] = stamp.seq
		}
	} else {
		next = a.requestStatusRefresh(true)
	}
	result := r.message(a.cfg.Language)
	a.lastChangeKey = m.key
	a.lastChange = r
	return tea.Batch(a.setToast(result.text, result.err), next, a.readSummary())
}

func (r changeResult) message(lang string) toastMsg {
	tr := func(zh, en string) string {
		if lang == "en" {
			return en
		}
		return zh
	}
	info := operationLabels[r.action]
	text := tr(info.doneZH, info.doneEN) + " " + r.display
	switch r.outcome {
	case "submitted":
		text = tr("已提交命令，未观察到运行进程", "Command submitted, no running process observed") + " · " + r.display
	case "waiting":
		text = tr("已加载，等待触发", "Loaded, waiting for trigger") + " · " + r.display
	case "exited":
		text = fmt.Sprintf("%s %d · %s", tr("已退出，退出码", "Exited with code"), r.status.LastExitCode, r.display)
	}
	if r.err == nil {
		return toastMsg{text: text}
	}
	stepName := func(step string) string {
		if lang == "en" {
			return step
		}
		names := map[string]string{"start": "启动", "enable": "启用", "disable": "禁用", "stop": "停止", "restart": "重启", "preflight": "查询变更前状态", "verify": "核验", "lock": "取得服务锁", "source": "核对来源", "load": "读取恢复点", "save": "保存恢复点"}
		if s := names[step]; s != "" {
			return s
		}
		return step
	}
	switch r.step {
	case "missing":
		text = tr("没有恢复点", "No restore point")
	case "mismatch":
		text = tr("恢复点目标或来源路径不匹配", "Restore target or source mismatch")
	case "cleanup":
		text = tr("状态已恢复，记录清理失败", "State restored, cleanup failed")
	case "changed":
		text = tr("状态已恢复，记录已变化，跳过删除", "State restored, record changed. Skipped deletion")
	default:
		text = stepName(r.step) + tr("失败", " failed")
		switch {
		case errors.Is(r.err, launchd.ErrAuthorizationDenied):
			text += tr("，授权被拒绝", " · authorization denied")
		case errors.Is(r.err, context.DeadlineExceeded):
			text += tr("，已超时", " · timed out")
		case errors.Is(r.err, context.Canceled):
			text += tr("，已取消", " · cancelled")
		}
		if len(r.completed) > 0 {
			done := make([]string, len(r.completed))
			for i, s := range r.completed {
				done[i] = stepName(s)
			}
			text += tr(" · 已完成 ", " · completed ") + strings.Join(done, ", ")
		}
		if r.saved {
			text += tr(" · R 恢复", " · R restore")
		}
		if r.attempted && r.status.Known() != nil {
			text += tr(" · 结果未知，等待复查", " · unknown result, awaiting verification")
		}
	}
	return toastMsg{text: text + " · " + r.display + " · " + r.err.Error(), err: true}
}
