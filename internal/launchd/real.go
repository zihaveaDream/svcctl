package launchd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type realController struct{}

// New returns a Controller that shells out to launchctl.
func New() Controller {
	return &realController{}
}

func uidTarget(label string) string {
	return fmt.Sprintf("gui/%d/%s", os.Getuid(), label)
}

func uidDomain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func (r *realController) Status(label string) (*Status, error) {
	cmd := exec.Command("launchctl", "print", uidTarget(label))
	out, err := cmd.CombinedOutput()
	if err != nil {
		// "Could not find service" -> treat as stopped, no error
		if strings.Contains(string(out), "Could not find service") ||
			strings.Contains(string(out), "service is not loaded") {
			return &Status{Label: label, State: StateStopped}, nil
		}
		return nil, fmt.Errorf("launchctl print: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return parsePrint(label, string(out)), nil
}

func (r *realController) Start(plistPath string) error {
	cmd := exec.Command("launchctl", "bootstrap", uidDomain(), plistPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		// already loaded is not a real error for our UX
		if strings.Contains(msg, "service already loaded") {
			return nil
		}
		return fmt.Errorf("bootstrap: %w: %s", err, msg)
	}
	return nil
}

func (r *realController) Stop(label string) error {
	cmd := exec.Command("launchctl", "bootout", uidTarget(label))
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "Could not find specified service") {
			return nil
		}
		return fmt.Errorf("bootout: %w: %s", err, msg)
	}
	return nil
}

func (r *realController) Restart(label string) error {
	cmd := exec.Command("launchctl", "kickstart", "-k", uidTarget(label))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("kickstart: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Compile-time guarantee.
var _ Controller = (*realController)(nil)

// Sentinel error placeholder for completeness.
var ErrNotImplemented = errors.New("not implemented")
