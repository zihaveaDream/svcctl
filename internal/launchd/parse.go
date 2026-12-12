package launchd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	reSourcePath = regexp.MustCompile(`(?m)^[ \t]*path[ \t]*=[ \t]*(.*)$`)
	reState      = regexp.MustCompile(`(?m)^\s*state\s*=\s*(.+?)\s*$`)
	rePID        = regexp.MustCompile(`(?m)^\s*pid\s*=\s*(\d+)\s*$`)
	reExit       = regexp.MustCompile(`(?m)^\s*last exit code\s*=\s*(-?\d+)\s*$`)
)

// parsePrint converts `launchctl print` output to a Status. Tolerant of
// missing fields; never returns an error.
func parsePrint(label, out string) *Status {
	st := &Status{Label: label, State: StateUnknown, Loaded: true}

	if m := reSourcePath.FindStringSubmatch(out); m != nil {
		st.SourcePath = strings.TrimSpace(m[1])
		if st.SourcePath == "" {
			st.StatusErr = fmt.Errorf("launchctl print %s: empty service path", label)
		}
	}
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
	if m := rePID.FindStringSubmatch(out); m != nil && st.State == StateRunning {
		pid, _ := strconv.Atoi(m[1])
		st.PID = pid
	}
	if m := reExit.FindStringSubmatch(out); m != nil {
		code, _ := strconv.Atoi(m[1])
		st.ExitKnown = true
		st.LastExitCode = code
		// Crashed = not running AND last exit != 0
		if st.State == StateStopped && code != 0 {
			st.State = StateCrashed
		}
	}
	return st
}

// parseDisabled accepts launchctl's braced table or a nonempty sequence of
// key/value pairs. An empty command response is distinct from an empty table.
func parseDisabled(out string) (map[string]bool, error) {
	body := strings.TrimSpace(out)
	if strings.HasPrefix(body, "disabled services") {
		heading, value, ok := strings.Cut(body, "=")
		if !ok || strings.TrimSpace(heading) != "disabled services" || !strings.HasPrefix(strings.TrimSpace(value), "{") {
			return nil, fmt.Errorf("print-disabled: invalid table heading")
		}
		body = strings.TrimSpace(value)
	}
	if body == "" {
		return nil, fmt.Errorf("print-disabled: empty response")
	}
	if strings.HasPrefix(body, "{") {
		if !strings.HasSuffix(body, "}") {
			return nil, fmt.Errorf("print-disabled: incomplete table")
		}
		body = body[1 : len(body)-1]
	}
	table := make(map[string]bool)
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=>")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("print-disabled: invalid row %q", line)
		}
		if key[0] == '"' || key[0] == '\'' {
			if len(key) < 2 || key[len(key)-1] != key[0] {
				return nil, fmt.Errorf("print-disabled: unmatched quote in %q", line)
			}
			key = key[1 : len(key)-1]
		} else if strings.ContainsAny(key, "\"'{}") {
			return nil, fmt.Errorf("print-disabled: invalid key %q", key)
		}
		if _, exists := table[key]; exists || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("print-disabled: invalid or repeated key %q", key)
		}
		switch strings.TrimSpace(value) {
		case "true", "disabled":
			table[key] = true
		case "false", "enabled":
			table[key] = false
		default:
			return nil, fmt.Errorf("print-disabled: invalid value for %q", key)
		}
	}
	return table, nil
}
