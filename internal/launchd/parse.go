package launchd

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	reState = regexp.MustCompile(`(?m)^\s*state\s*=\s*(.+?)\s*$`)
	rePID   = regexp.MustCompile(`(?m)^\s*pid\s*=\s*(\d+)\s*$`)
	reExit  = regexp.MustCompile(`(?m)^\s*last exit code\s*=\s*(-?\d+)\s*$`)
)

// parsePrint converts `launchctl print` output to a Status. Tolerant of
// missing fields; never returns an error.
func parsePrint(label, out string) *Status {
	st := &Status{Label: label, State: StateUnknown, Enabled: true}

	if m := reState.FindStringSubmatch(out); m != nil {
		stateStr := strings.TrimSpace(m[1])
		switch stateStr {
		case "running":
			st.State = StateRunning
		case "not running", "waiting":
			st.State = StateStopped
		default:
			st.State = StateUnknown
		}
	}
	if m := rePID.FindStringSubmatch(out); m != nil {
		pid, _ := strconv.Atoi(m[1])
		st.PID = pid
	}
	if m := reExit.FindStringSubmatch(out); m != nil {
		code, _ := strconv.Atoi(m[1])
		st.LastExitCode = code
		// Crashed = not running AND last exit != 0
		if st.State == StateStopped && code != 0 {
			st.State = StateCrashed
		}
	}
	return st
}
