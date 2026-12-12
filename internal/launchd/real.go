package launchd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type realController struct {
	ctx context.Context
	run func(context.Context, time.Duration, string, ...string) ([]byte, error)
}

var (
	ErrAuthorizationDenied = errors.New("administrator authorization denied")
	ErrNotImplemented      = errors.New("not implemented")
)

const (
	launchctlQueryTimeout    = 3 * time.Second
	launchctlMutationTimeout = 30 * time.Second
	statusWorkerLimit        = 4
	authorizationTimeout     = 120 * time.Second
)

// New returns a Controller that shells out to launchctl.
func New() Controller {
	return &realController{}
}

func (r *realController) context() context.Context {
	if r.ctx != nil {
		return r.ctx
	}
	return context.Background()
}

func (r *realController) output(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx := r.context()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.run != nil {
		return r.run(ctx, timeout, name, args...)
	}
	return commandOutput(ctx, timeout, name, args...)
}

func userID() string {
	if sudoUID := os.Getenv("SUDO_UID"); sudoUID != "" {
		return sudoUID
	}
	return fmt.Sprint(os.Getuid())
}

func targetName(t Target) string {
	switch t.Domain {
	case DomainSystem:
		return "system/" + t.Label
	default:
		return fmt.Sprintf("gui/%s/%s", userID(), t.Label)
	}
}

func targetDomain(t Target) string {
	switch t.Domain {
	case DomainSystem:
		return "system"
	default:
		return fmt.Sprintf("gui/%s", userID())
	}
}

func (r *realController) Status(target Target) (*Status, error) {
	if err := validateTarget(target); err != nil {
		return nil, err
	}
	out, err := r.output(launchctlQueryTimeout, "launchctl", "print", targetName(target))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("launchctl print: %w", err)
		}
		// An unloaded service has no process, but enablement is independent.
		if strings.Contains(string(out), "Could not find service") ||
			strings.Contains(string(out), "service is not loaded") {
			return &Status{Label: target.Label, Target: target, State: StateStopped}, nil
		}
		return nil, fmt.Errorf("launchctl print: %w: %s", err, strings.TrimSpace(string(out)))
	}
	st := parsePrint(target.Label, string(out))
	st.Target = target
	return st, nil
}

func (r *realController) disabled(target Target) (map[string]bool, error) {
	out, err := r.output(launchctlQueryTimeout, "launchctl", "print-disabled", targetDomain(target))
	if err != nil {
		return nil, fmt.Errorf("print-disabled %s: %w: %s", targetDomain(target), err, strings.TrimSpace(string(out)))
	}
	return parseDisabled(string(out))
}

func (r *realController) IsEnabled(target Target) (bool, error) {
	if err := validateTarget(target); err != nil {
		return false, err
	}
	table, err := r.disabled(target)
	return err == nil && !table[target.Label], err
}

// Snapshot gets all service states with bounded concurrency and reads the
// disabled-service table only once per launchd domain. The old per-service
// Status/IsEnabled API remains available for targeted refreshes and callers
// that do not need a bulk snapshot.
func (r *realController) Snapshot(targets []Target) map[string]*Status {
	result := make(map[string]*Status, len(targets))
	if len(targets) == 0 {
		return result
	}

	type disabledTable struct {
		entries map[string]bool
		err     error
	}
	tables := make(map[Domain]disabledTable, 2)
	for _, target := range targets {
		if _, seen := tables[target.Domain]; !seen {
			entries, err := r.disabled(target)
			tables[target.Domain] = disabledTable{entries: entries, err: err}
		}
	}

	statuses := make([]*Status, len(targets))
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(statusWorkerLimit, len(targets)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				target := targets[index]
				raw, err := r.Status(target)
				status := copyStatus(target, raw, err)
				table := tables[target.Domain]
				status.EnabledErr = table.err
				status.EnabledKnown = table.err == nil
				status.Enabled = status.EnabledKnown && !table.entries[target.Label]
				statuses[index] = status
			}
		}()
	}
	for index := range targets {
		jobs <- index
	}
	close(jobs)
	workers.Wait()

	for index, target := range targets {
		result[target.Key()] = statuses[index]
	}
	return result
}

func (r *realController) Start(target Target, plistPath string) error {
	if strings.TrimSpace(plistPath) == "" {
		return errors.New("bootstrap: missing plist path")
	}
	err := r.runLaunchctl(target, "bootstrap", targetDomain(target), filepath.Clean(plistPath))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrAuthorizationDenied) {
			return err
		}
		msg := err.Error()
		if strings.Contains(msg, "service already loaded") || strings.Contains(msg, "already bootstrapped") {
			return nil
		}
		return err
	}
	return nil
}

func (r *realController) Stop(target Target) error {
	err := r.runLaunchctl(target, "bootout", targetName(target))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrAuthorizationDenied) {
			return err
		}
		msg := err.Error()
		if strings.Contains(msg, "Could not find specified service") ||
			strings.Contains(msg, "service is not loaded") ||
			strings.Contains(msg, "No such process") {
			return nil
		}
		return err
	}
	return nil
}

func (r *realController) Restart(target Target) error {
	return r.runLaunchctl(target, "kickstart", "-k", targetName(target))
}

func (r *realController) Enable(target Target) error {
	return r.runLaunchctl(target, "enable", targetName(target))
}

func (r *realController) Disable(target Target) error {
	return r.runLaunchctl(target, "disable", targetName(target))
}

func (r *realController) Restore(record RestoreRecord) error {
	_, err := RestoreVerified(r.context(), r, record)
	return err
}

func (r *realController) runLaunchctl(target Target, args ...string) error {
	if err := validateTarget(target); err != nil {
		return err
	}
	if target.Domain == DomainSystem && os.Geteuid() != 0 {
		return r.runPrivilegedLaunchctl(args...)
	}
	out, err := r.output(launchctlMutationTimeout, "launchctl", args...)
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (r *realController) runPrivilegedLaunchctl(args ...string) error {
	parts := []string{"/bin/launchctl"}
	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}
	script := fmt.Sprintf("do shell script %q with administrator privileges", strings.Join(parts, " "))
	out, err := r.output(authorizationTimeout, "osascript", "-e", script)
	if err != nil {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && (strings.Contains(string(out), "(-128)") || strings.Contains(string(out), "(-60005)")) {
			err = errors.Join(ErrAuthorizationDenied, err)
		}
		return fmt.Errorf("admin launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func commandOutput(parent context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	return out, err
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// Compile-time guarantee.
var _ Controller = (*realController)(nil)
var _ Snapshotter = (*realController)(nil)
