package launchd

import (
	"sync"
)

// FakeController is an in-memory Controller for tests.
type FakeController struct {
	mu       sync.Mutex
	statuses map[string]*Status
	enabled  map[string]bool
	StartLog []string // target/plist passed to Start
	StopLog  []string // targets passed to Stop
	RestLog  []string // targets passed to Restart
	EnLog    []string // targets passed to Enable
	DisLog   []string // targets passed to Disable
	StartErr error
	StopErr  error
	RestErr  error
	EnErr    error
	DisErr   error
}

func NewFake() *FakeController {
	return &FakeController{statuses: map[string]*Status{}, enabled: map[string]bool{}}
}

func (f *FakeController) Set(label string, st *Status) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statuses[label] = st
}

func (f *FakeController) Status(target Target) (*Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.statuses[targetKey(target)]
	if !ok {
		st, ok = f.statuses[target.Label]
	}
	if !ok {
		return &Status{Label: target.Label, Target: target, State: StateStopped, Enabled: true}, nil
	}
	return st, nil
}

func (f *FakeController) IsEnabled(target Target) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	enabled, ok := f.enabled[targetKey(target)]
	if !ok {
		return true, nil
	}
	return enabled, nil
}

func (f *FakeController) Start(target Target, plistPath string) error {
	if f.StartErr != nil {
		return f.StartErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.StartLog = append(f.StartLog, targetKey(target)+" "+plistPath)
	return nil
}

func (f *FakeController) Stop(target Target) error {
	if f.StopErr != nil {
		return f.StopErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.StopLog = append(f.StopLog, targetKey(target))
	return nil
}

func (f *FakeController) Restart(target Target) error {
	if f.RestErr != nil {
		return f.RestErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.RestLog = append(f.RestLog, targetKey(target))
	return nil
}

func (f *FakeController) Enable(target Target) error {
	if f.EnErr != nil {
		return f.EnErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled[targetKey(target)] = true
	f.EnLog = append(f.EnLog, targetKey(target))
	return nil
}

func (f *FakeController) Disable(target Target) error {
	if f.DisErr != nil {
		return f.DisErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled[targetKey(target)] = false
	f.DisLog = append(f.DisLog, targetKey(target))
	return nil
}

func (f *FakeController) Restore(record RestoreRecord) error {
	if record.WasRunning {
		if record.WasEnabled {
			if err := f.Enable(record.Target); err != nil {
				return err
			}
		}
		if err := f.Start(record.Target, record.PlistPath); err != nil {
			return err
		}
		if !record.WasEnabled {
			return f.Disable(record.Target)
		}
		return nil
	}
	if err := f.Stop(record.Target); err != nil {
		return err
	}
	if record.WasEnabled {
		return f.Enable(record.Target)
	}
	return f.Disable(record.Target)
}

func targetKey(target Target) string {
	return target.Key()
}

// Compile-time guarantee.
var _ Controller = (*FakeController)(nil)
