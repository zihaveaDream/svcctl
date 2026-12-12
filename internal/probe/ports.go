package probe

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"slices"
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
	listeners, err := ListenersContext(ctx, pid)
	return listeners.Ports(), err
}

// Listener preserves the socket type for wildcard addresses as reported by lsof.
type Listener struct {
	Address string
	Family  string
	Port    int
}

type Listeners []Listener

func (listeners Listeners) Ports() []int {
	var ports []int
	for _, l := range listeners {
		ports = append(ports, l.Port)
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}

func ListenersContext(ctx context.Context, pid int) (Listeners, error) {
	if pid <= 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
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
	return parseListeners(string(out)), nil
}

func parseLsofPorts(out string) []int {
	return parseListeners(out).Ports()
}

func parseListeners(out string) Listeners {
	var listeners Listeners
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		n := len(fields)
		if n < 3 || fields[n-3] != "TCP" || fields[n-1] != "(LISTEN)" {
			continue
		}
		host, portText, err := net.SplitHostPort(fields[n-2])
		if err != nil || host == "" {
			continue
		}
		port, err := strconv.Atoi(portText)
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		l := Listener{Address: host, Port: port}
		if host == "*" {
			for _, field := range fields[:n-3] {
				if field == "IPv4" || field == "IPv6" {
					l.Family = field
				}
			}
		} else if address, err := netip.ParseAddr(host); err == nil {
			l.Address = address.String()
			if address.Is4() {
				l.Family = "IPv4"
			} else {
				l.Family = "IPv6"
			}
		}
		listeners = append(listeners, l)
	}
	slices.SortFunc(listeners, func(a, b Listener) int {
		return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.Family, b.Family), cmp.Compare(a.Address, b.Address))
	})
	return slices.Compact(listeners)
}
