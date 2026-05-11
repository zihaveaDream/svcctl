package probe

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Ports returns TCP LISTEN ports held by pid via lsof.
func Ports(pid int) ([]int, error) {
	if pid <= 0 {
		return nil, nil
	}
	cmd := exec.Command("lsof", "-aP", "-iTCP", "-sTCP:LISTEN", "-p", strconv.Itoa(pid))
	out, err := cmd.Output()
	if err != nil {
		// lsof exits 1 if pid has no listening sockets - normal.
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("lsof: %w", err)
	}
	return parseLsofPorts(string(out)), nil
}

// matches "TCP *:1080 (LISTEN)" or "TCP 127.0.0.1:8080 (LISTEN)"
var rePort = regexp.MustCompile(`TCP\s+\S+:(\d+)\s+\(LISTEN\)`)

func parseLsofPorts(out string) []int {
	seen := map[int]struct{}{}
	for _, line := range strings.Split(out, "\n") {
		m := rePort.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		p, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		seen[p] = struct{}{}
	}
	out_ := make([]int, 0, len(seen))
	for p := range seen {
		out_ = append(out_, p)
	}
	return out_
}
