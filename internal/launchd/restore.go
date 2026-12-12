package launchd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const verificationTimeout = 5 * time.Second

// RestoreError reports commands that completed before the failing step.
// A completed bootstrap is not itself evidence that a process started.
type RestoreError struct {
	Step      string
	Completed []string
	Err       error
}

func (e *RestoreError) Error() string {
	if len(e.Completed) > 0 {
		return fmt.Sprintf("completed %s; %s: %v", strings.Join(e.Completed, ", "), e.Step, e.Err)
	}
	return fmt.Sprintf("%s: %v", e.Step, e.Err)
}

func (e *RestoreError) Unwrap() error { return e.Err }

func validateTarget(target Target) error {
	if (target.Domain != DomainUser && target.Domain != DomainSystem) || strings.TrimSpace(target.Label) == "" || strings.ContainsAny(target.Label, "/\x00\n\r") {
		return fmt.Errorf("invalid launchd target (domain %d, label %q)", target.Domain, target.Label)
	}
	return nil
}

// CheckSource compares the observed launchd job with the selected plist. An
// unloaded job or a legacy controller may have no source path to compare.
// Different path spellings are valid only when they refer to the same file.
func (s *Status) CheckSource(expected string) error {
	if s == nil {
		return errors.New("missing service status")
	}
	actual := s.SourcePath
	if actual == "" {
		return s.StatusErr
	}
	mismatch := fmt.Errorf("%s: launchd path %q does not match selected plist %q", s.Target.Key(), actual, expected)
	if !filepath.IsAbs(actual) || !filepath.IsAbs(expected) {
		return mismatch
	}
	if actual == expected && filepath.Clean(actual) == actual {
		return nil
	}
	loaded, err := os.Stat(actual)
	if err != nil {
		return fmt.Errorf("%w: %w", mismatch, err)
	}
	selected, err := os.Stat(expected)
	if err != nil {
		return fmt.Errorf("%w: %w", mismatch, err)
	}
	if !os.SameFile(loaded, selected) {
		return mismatch
	}
	return nil
}

// restorePlan deals only in the two recorded dimensions. In particular, do not
// boot out a loaded, idle service to match an already stopped restore point.
func restorePlan(st *Status, r RestoreRecord) ([]string, error) {
	if err := st.Known(); err != nil {
		return nil, err
	}
	if err := st.CheckSource(r.PlistPath); err != nil {
		return nil, err
	}
	var steps []string
	running := st.State == StateRunning
	if !r.WasRunning && running {
		steps = append(steps, "stop")
	}
	if r.WasEnabled && !st.Enabled {
		steps = append(steps, "enable")
	}
	if r.WasRunning && !running {
		if !filepath.IsAbs(r.PlistPath) {
			return nil, errors.New("restore start: expected absolute plist path")
		}
		if !st.Loaded {
			steps = append(steps, "start")
		}
		// A loaded job may still be waiting for an event. Do not reload or
		// force-restart it. Confirm the process before attempting disable.
		steps = append(steps, "verify-running")
	}
	if !r.WasEnabled && (st.Enabled || r.WasRunning && !running) {
		steps = append(steps, "disable")
	}
	return steps, nil
}

// RestoreVerified executes a plan against a fresh sample. The caller holds the
// target lock and checks the on-disk plist against the selected service first.
func RestoreVerified(ctx context.Context, c Controller, r RestoreRecord) (*Status, error) {
	var completed []string
	fail := func(step string, err error) error { return &RestoreError{Step: step, Completed: completed, Err: err} }
	if err := validateTarget(r.Target); err != nil {
		return nil, fail("preflight", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fail("preflight", err)
	}
	c = WithContext(ctx, c)
	st := Query(c, r.Target)
	steps, err := restorePlan(st, r)
	if err != nil {
		return st, fail("preflight", err)
	}
	fresh := true
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			if !fresh {
				st = readAfterMutation(ctx, c, r.Target)
			}
			return st, fail(step, err)
		}
		switch step {
		case "enable":
			err = c.Enable(r.Target)
		case "disable":
			if fresh && !st.Enabled {
				continue
			}
			err = c.Disable(r.Target)
		case "stop":
			err = c.Stop(r.Target)
		case "start":
			err = c.Start(r.Target, r.PlistPath)
		case "verify-running":
			st, err = waitRunning(ctx, c, r.Target, r.PlistPath)
			if err != nil {
				if ctx.Err() != nil && st.Known() != nil {
					st = readAfterMutation(ctx, c, r.Target)
				}
				return st, fail("verify", err)
			}
			fresh = true
			continue
		}
		if err != nil {
			return readAfterMutation(ctx, c, r.Target), fail(step, err)
		}
		completed = append(completed, step)
		fresh = false
	}
	if !fresh {
		readCtx, cancel := context.WithTimeout(ctx, verificationTimeout)
		st = Query(WithContext(readCtx, c), r.Target)
		cancel()
		if ctx.Err() != nil && st.Known() != nil {
			st = readAfterMutation(ctx, c, r.Target)
		}
	}
	if err := ctx.Err(); err != nil {
		return st, fail("verify", err)
	}
	if err := st.Known(); err != nil {
		return st, fail("verify", err)
	}
	if err := st.CheckSource(r.PlistPath); err != nil {
		return st, fail("verify", err)
	}
	if st.Enabled != r.WasEnabled || (st.State == StateRunning) != r.WasRunning {
		return st, fail("verify", fmt.Errorf("%s: state=%s enabled=%t, expected running=%t enabled=%t", r.Target.Key(), st.State, st.Enabled, r.WasRunning, r.WasEnabled))
	}
	return st, nil
}

// A mutation may have taken effect before an authorization interruption.
// Use an independent bounded readback, never a second mutation.
func readAfterMutation(ctx context.Context, c Controller, target Target) *Status {
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), verificationTimeout)
	defer cancel()
	return Query(WithContext(readCtx, c), target)
}

func waitRunning(ctx context.Context, c Controller, target Target, expectedPath string) (*Status, error) {
	deadline, cancel := context.WithTimeout(ctx, verificationTimeout)
	defer cancel()
	c = WithContext(deadline, c)
	for {
		st := Query(c, target)
		if err := st.Known(); err != nil {
			return st, err
		}
		if err := st.CheckSource(expectedPath); err != nil {
			return st, err
		}
		if st.State == StateRunning {
			return st, nil
		}
		select {
		case <-deadline.Done():
			return st, fmt.Errorf("%s: state=%s loaded=%t: %w", target.Key(), st.State, st.Loaded, deadline.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
