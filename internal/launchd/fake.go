package launchd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
)

type Call struct {
	Action    string
	Target    Target
	PlistPath string
}

// FakeController is an in-memory Controller for tests. Configure failure hooks
// before starting commands. Before runs outside the lock so a test can delay a
// step or advance the simulated service while a mutation is in progress.
type FakeController struct {
	mu         sync.Mutex
	statuses   map[string]Status
	calls      []Call
	Before     func(string, Target) error
	NoChange   bool
	StatusErr  error
	EnabledErr error
	StartLog   []string // target/plist passed to Start
	StopLog    []string // targets passed to Stop
	RestLog    []string // targets passed to Restart
	EnLog      []string // targets passed to Enable
	DisLog     []string // targets passed to Disable
	StartErr   error
	StopErr    error
	RestErr    error
	EnErr      error
	DisErr     error
}

func NewFake() *FakeController {
	return &FakeController{statuses: map[string]Status{}}
}

func (f *FakeController) Set(label string, st *Status) {
	target := st.Target.WithDefaultLabel(label)
	if strings.HasPrefix(label, "system/") {
		target = SystemTarget(strings.TrimPrefix(label, "system/"))
	}
	if strings.HasPrefix(label, "user/") {
		target = UserTarget(strings.TrimPrefix(label, "user/"))
	}
	f.SetTarget(target, st)
}

func (f *FakeController) SetTarget(target Target, st *Status) {
	f.mu.Lock()
	defer f.mu.Unlock()
	owned := *st
	owned.Target, owned.Label = target, target.Label
	owned.Loaded = owned.Loaded || owned.State == StateRunning
	owned.EnabledKnown = owned.EnabledErr == nil
	f.statuses[target.Key()] = owned
}

func (f *FakeController) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeController) before(action string, target Target, path string) error {
	if err := validateTarget(target); err != nil {
		return err
	}
	f.mu.Lock()
	f.calls = append(f.calls, Call{Action: action, Target: target, PlistPath: path})
	f.mu.Unlock()
	if f.Before != nil {
		return f.Before(action, target)
	}
	return nil
}

// The caller holds f.mu.
func (f *FakeController) current(target Target) Status {
	if st, found := f.statuses[target.Key()]; found {
		return st
	}
	return Status{Target: target, Label: target.Label, State: StateStopped, Enabled: true, EnabledKnown: true}
}

func (f *FakeController) Status(target Target) (*Status, error) {
	if err := f.before("status", target, ""); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.StatusErr != nil {
		return nil, f.StatusErr
	}
	st := f.current(target)
	return &st, st.StatusErr
}

func (f *FakeController) IsEnabled(target Target) (bool, error) {
	if err := f.before("is-enabled", target, ""); err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.EnabledErr != nil {
		return false, f.EnabledErr
	}
	st := f.current(target)
	return st.Enabled, st.EnabledErr
}

func (f *FakeController) Start(target Target, plistPath string) error {
	if strings.TrimSpace(plistPath) == "" {
		return errors.New("bootstrap: missing plist path")
	}
	if err := f.before("start", target, plistPath); err != nil {
		return err
	}
	if f.StartErr != nil {
		return f.StartErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.StartLog = append(f.StartLog, target.Key()+" "+plistPath)
	if !f.NoChange {
		st := f.current(target)
		if st.Loaded {
			return nil
		}
		st.Loaded, st.State, st.PID = true, StateRunning, 1
		st.SourcePath = plistPath
		f.statuses[target.Key()] = st
	}
	return nil
}

func (f *FakeController) Stop(target Target) error {
	if err := f.before("stop", target, ""); err != nil {
		return err
	}
	if f.StopErr != nil {
		return f.StopErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.StopLog = append(f.StopLog, target.Key())
	if !f.NoChange {
		st := f.current(target)
		st.Loaded, st.State, st.PID = false, StateStopped, 0
		st.SourcePath = ""
		f.statuses[target.Key()] = st
	}
	return nil
}

func (f *FakeController) Restart(target Target) error {
	if err := f.before("restart", target, ""); err != nil {
		return err
	}
	if f.RestErr != nil {
		return f.RestErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.RestLog = append(f.RestLog, target.Key())
	if !f.NoChange {
		st := f.current(target)
		st.Loaded, st.State, st.PID = true, StateRunning, st.PID+1
		f.statuses[target.Key()] = st
	}
	return nil
}

func (f *FakeController) Enable(target Target) error {
	if err := f.before("enable", target, ""); err != nil {
		return err
	}
	if f.EnErr != nil {
		return f.EnErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.EnLog = append(f.EnLog, target.Key())
	if !f.NoChange {
		st := f.current(target)
		st.Enabled = true
		f.statuses[target.Key()] = st
	}
	return nil
}

func (f *FakeController) Disable(target Target) error {
	if err := f.before("disable", target, ""); err != nil {
		return err
	}
	if f.DisErr != nil {
		return f.DisErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.DisLog = append(f.DisLog, target.Key())
	if !f.NoChange {
		st := f.current(target)
		st.Enabled = false
		f.statuses[target.Key()] = st
	}
	return nil
}

func (f *FakeController) Restore(record RestoreRecord) error {
	_, err := RestoreVerified(context.Background(), f, record)
	return err
}

// Compile-time guarantee.
var _ Controller = (*FakeController)(nil)
