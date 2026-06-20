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
	Target       Target
	State        State
	Enabled      bool
	PID          int
	LastExitCode int
	StartedAt    time.Time
}

type Domain int

const (
	DomainUser Domain = iota
	DomainSystem
)

func (d Domain) String() string {
	switch d {
	case DomainSystem:
		return "system"
	default:
		return "user"
	}
}

type Target struct {
	Label  string
	Domain Domain
}

func UserTarget(label string) Target {
	return Target{Label: label, Domain: DomainUser}
}

func SystemTarget(label string) Target {
	return Target{Label: label, Domain: DomainSystem}
}

func (t Target) WithDefaultLabel(label string) Target {
	if t.Label == "" {
		t.Label = label
	}
	return t
}

func (t Target) Key() string {
	return t.Domain.String() + "/" + t.Label
}

type RestoreRecord struct {
	Target     Target
	PlistPath  string
	WasEnabled bool
	WasRunning bool
}

// Controller talks to launchctl. Implementations: realController, FakeController.
type Controller interface {
	Status(target Target) (*Status, error)
	IsEnabled(target Target) (bool, error)
	Start(target Target, plistPath string) error
	Stop(target Target) error
	Restart(target Target) error
	Enable(target Target) error
	Disable(target Target) error
	Restore(record RestoreRecord) error
}
