package probe

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Ports returns TCP LISTEN ports held by pid via lsof.
func Ports(pid int) ([]int, error) {
	return PortsContext(context.Background(), pid)
}

// PortsContext discovers listening ports without DNS resolution and allows the
// caller to bound or cancel the lsof process.
func PortsContext(ctx context.Context, pid int) ([]int, error) {
	if pid <= 0 {
		return nil, nil
	}
	cmd := exec.CommandContext(ctx, "lsof", "-n", "-aP", "-iTCP", "-sTCP:LISTEN", "-p", strconv.Itoa(pid))
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("lsof: %w", ctx.Err())
		}
		// lsof exits 1 if pid has no listening sockets - normal.
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 && len(ee.Stderr) == 0 {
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
