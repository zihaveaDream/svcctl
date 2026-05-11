package launchd

import (
	"fmt"
	"sync"
)

// FakeController is an in-memory Controller for tests.
type FakeController struct {
	mu       sync.Mutex
	statuses map[string]*Status
	StartLog []string // plist paths passed to Start
	StopLog  []string // labels passed to Stop
	RestLog  []string // labels passed to Restart
	StartErr error
	StopErr  error
	RestErr  error
}

func NewFake() *FakeController {
	return &FakeController{statuses: map[string]*Status{}}
}

func (f *FakeController) Set(label string, st *Status) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statuses[label] = st
}

func (f *FakeController) Status(label string) (*Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.statuses[label]
	if !ok {
		return &Status{Label: label, State: StateStopped}, nil
	}
	return st, nil
}

func (f *FakeController) Start(plistPath string) error {
	if f.StartErr != nil {
		return f.StartErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.StartLog = append(f.StartLog, plistPath)
	return nil
}

func (f *FakeController) Stop(label string) error {
	if f.StopErr != nil {
		return f.StopErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.StopLog = append(f.StopLog, label)
	return nil
}

func (f *FakeController) Restart(label string) error {
	if f.RestErr != nil {
		return f.RestErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.RestLog = append(f.RestLog, label)
	return nil
}

// Compile-time guarantee.
var _ Controller = (*FakeController)(nil)

// Helper to keep gofmt happy with the unused fmt import in scaffolding builds.
var _ = fmt.Sprint
