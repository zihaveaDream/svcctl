package logtail

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strconv"
)

// Start runs `tail -n <initial> -F <path>` and streams each output line
// on the returned channel. The channel is closed when ctx is canceled
// or the process exits.
func Start(ctx context.Context, path string, initial int) (<-chan string, error) {
	cmd := exec.CommandContext(ctx, "tail", "-n", strconv.Itoa(initial), "-F", path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start tail: %w", err)
	}

	ch := make(chan string, 64)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			select {
			case ch <- sc.Text():
			case <-ctx.Done():
				return
			}
		}
		_ = cmd.Wait()
	}()
	return ch, nil
}
