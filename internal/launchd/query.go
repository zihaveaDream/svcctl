package launchd

import (
	"context"
	"errors"
	"fmt"
)

// WithContext binds only commands issued by this copy of the real controller.
// Controller-only implementations can still run, even if they cannot cancel.
func WithContext(ctx context.Context, c Controller) Controller {
	if real, ok := c.(*realController); ok {
		bound := *real
		bound.ctx = ctx
		return &bound
	}
	return c
}

// Known checks the two independent readings required for a restore point.
func (s *Status) Known() error {
	if s == nil {
		return errors.New("missing service status")
	}
	if err := errors.Join(s.StatusErr, s.EnabledErr); err != nil {
		return err
	}
	if s.State != StateRunning && s.State != StateStopped && s.State != StateCrashed {
		return fmt.Errorf("%s: %s service state", s.Target.Key(), s.State)
	}
	if !s.EnabledKnown {
		return fmt.Errorf("%s: enabled state unknown", s.Target.Key())
	}
	return nil
}

func copyStatus(target Target, st *Status, err error) *Status {
	if err == nil {
		switch {
		case st == nil:
			err = errors.New("missing service status")
		case st.Target != (Target{}) && st.Target != target || st.Label != "" && st.Label != target.Label:
			err = fmt.Errorf("mismatched status for %s", target.Key())
		}
	}
	if err != nil {
		return &Status{Target: target, Label: target.Label, State: StateUnknown, StatusErr: err}
	}
	owned := *st
	owned.Target, owned.Label = target, target.Label
	return &owned
}

// Query samples both dimensions even if one of them fails.
func Query(c Controller, target Target) *Status {
	raw, err := c.Status(target)
	st := copyStatus(target, raw, err)
	st.Enabled, st.EnabledErr = c.IsEnabled(target)
	st.EnabledKnown = st.EnabledErr == nil
	if !st.EnabledKnown {
		st.Enabled = false
	}
	return st
}

// Snapshot normalizes both the batched and Controller-only paths. Never expose
// controller-owned pointers or discard a failed target from a partial response.
func Snapshot(c Controller, targets []Target) map[string]*Status {
	result := make(map[string]*Status, len(targets))
	if batch, ok := c.(Snapshotter); ok {
		states := batch.Snapshot(targets)
		for _, target := range targets {
			key := target.Key()
			result[key] = copyStatus(target, states[key], nil)
		}
	} else {
		for _, target := range targets {
			result[target.Key()] = Query(c, target)
		}
	}
	return result
}
