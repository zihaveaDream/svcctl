package launchd

import "time"

type State int

const (
	StateUnknown State = iota
	StateRunning
	StateStopped
	StateCrashed
	StateInvalid
)

func (s State) String() string {
	switch s {
	case StateRunning:
		return "running"
	case StateStopped:
		return "stopped"
	case StateCrashed:
		return "crashed"
	case StateInvalid:
		return "invalid"
	default:
		return "unknown"
	}
}

type Status struct {
	Label        string
	State        State
	PID          int
	LastExitCode int
	StartedAt    time.Time
}

// Controller talks to launchctl. Implementations: realController, FakeController.
type Controller interface {
	Status(label string) (*Status, error)
	Start(plistPath string) error
	Stop(label string) error
	Restart(label string) error
}
