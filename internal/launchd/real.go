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

type realController struct{}

const (
	launchctlQueryTimeout    = 3 * time.Second
	launchctlMutationTimeout = 30 * time.Second
	statusWorkerLimit        = 4
)

// New returns a Controller that shells out to launchctl.
func New() Controller {
	return &realController{}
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
	out, err := commandOutput(launchctlQueryTimeout, "launchctl", "print", targetName(target))
	if err != nil {
		// "Could not find service" -> treat as stopped, no error
		if strings.Contains(string(out), "Could not find service") ||
			strings.Contains(string(out), "service is not loaded") {
			return &Status{Label: target.Label, Target: target, State: StateStopped, Enabled: true}, nil
		}
		return nil, fmt.Errorf("launchctl print: %w: %s", err, strings.TrimSpace(string(out)))
	}
	st := parsePrint(target.Label, string(out))
	st.Target = target
	return st, nil
}

func (r *realController) IsEnabled(target Target) (bool, error) {
	out, err := commandOutput(launchctlQueryTimeout, "launchctl", "print-disabled", targetDomain(target))
	if err != nil {
		return false, fmt.Errorf("print-disabled: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return parseEnabled(target.Label, string(out)), nil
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

	disabledOutput := make(map[Domain]string, 2)
	seenDomain := make(map[Domain]bool, 2)
	for _, target := range targets {
		if seenDomain[target.Domain] {
			continue
		}
		seenDomain[target.Domain] = true
		out, err := commandOutput(launchctlQueryTimeout, "launchctl", "print-disabled", targetDomain(target))
		if err == nil {
			disabledOutput[target.Domain] = string(out)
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
				status, err := r.Status(target)
				if err != nil {
					status = &Status{Label: target.Label, Target: target, State: StateUnknown, Enabled: true}
				}
				if out, ok := disabledOutput[target.Domain]; ok {
					status.Enabled = parseEnabled(target.Label, out)
				}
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

func parseEnabled(label, out string) bool {
	quoted := `"` + label + `"`
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, quoted) || strings.Contains(line, label+" =>") {
			return !(strings.Contains(line, "=> true") || strings.Contains(line, "=> disabled"))
		}
	}
	return true
}

func (r *realController) Start(target Target, plistPath string) error {
	err := runLaunchctl(target, true, "bootstrap", targetDomain(target), filepath.Clean(plistPath))
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "service already loaded") || strings.Contains(msg, "already bootstrapped") {
			return nil
		}
		return err
	}
	return nil
}

func (r *realController) Stop(target Target) error {
	err := runLaunchctl(target, true, "bootout", targetName(target))
	if err != nil {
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
	return runLaunchctl(target, true, "kickstart", "-k", targetName(target))
}

func (r *realController) Enable(target Target) error {
	return runLaunchctl(target, true, "enable", targetName(target))
}

func (r *realController) Disable(target Target) error {
	return runLaunchctl(target, true, "disable", targetName(target))
}

func (r *realController) Restore(record RestoreRecord) error {
	if record.WasRunning {
		if record.WasEnabled {
			if err := r.Enable(record.Target); err != nil {
				return err
			}
		}
		if record.PlistPath == "" {
			return errors.New("restore start: missing plist path")
		}
		if err := r.Start(record.Target, record.PlistPath); err != nil {
			return err
		}
		if !record.WasEnabled {
			return r.Disable(record.Target)
		}
		return nil
	}
	if err := r.Stop(record.Target); err != nil {
		return err
	}
	if record.WasEnabled {
		return r.Enable(record.Target)
	}
	return r.Disable(record.Target)
}

func runLaunchctl(target Target, mutate bool, args ...string) error {
	if target.Domain == DomainSystem && mutate && os.Geteuid() != 0 {
		return runPrivilegedLaunchctl(args...)
	}
	out, err := commandOutput(launchctlMutationTimeout, "launchctl", args...)
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func runPrivilegedLaunchctl(args ...string) error {
	parts := []string{"/bin/launchctl"}
	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}
	script := fmt.Sprintf("do shell script %q with administrator privileges", strings.Join(parts, " "))
	cmd := exec.Command("osascript", "-e", script)
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("admin launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func commandOutput(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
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

// Sentinel error placeholder for completeness.
var ErrNotImplemented = errors.New("not implemented")
