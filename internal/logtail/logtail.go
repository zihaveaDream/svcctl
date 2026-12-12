package logtail

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Start runs `tail -n <initial> -F <path>` and streams each output line
// on the returned channel. The channel is closed when ctx is canceled
// or the process exits.
func Start(ctx context.Context, path string, initial int) (<-chan string, error) {
	stream, err := Open(ctx, path, initial)
	if err != nil {
		return nil, err
	}
	return stream.Lines, nil
}

// Stream closes both channels after the process has been reaped.
type Stream struct {
	Lines <-chan string
	Done  <-chan struct{}
	err   error
}

func (s *Stream) Err() error { <-s.Done; return s.err }

// Open checks the source before starting tail. With -F, a missing path may
// otherwise be retried forever while a caller switches away from a good log.
func Open(ctx context.Context, path string, initial int) (*Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular log file", path)
	}
	return run(ctx, exec.CommandContext(ctx, "tail", "-n", strconv.Itoa(initial), "-F", path))
}

func run(ctx context.Context, cmd *exec.Cmd) (*Stream, error) {
	var stderr errorSummary
	cmd.Stderr = &stderr
	cmd.WaitDelay = 250 * time.Millisecond
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		stdout.Close()
		return nil, fmt.Errorf("start tail: %w", err)
	}

	ch := make(chan string, 64)
	done := make(chan struct{})
	stream := &Stream{Lines: ch, Done: done}
	go func() {
		defer close(ch)
		defer close(done)
		stopClose := context.AfterFunc(ctx, func() { stdout.Close() })
		readErr := readLines(ctx, stdout, ch)
		stopClose()
		if readErr != nil {
			stdout.Close()
			_ = cmd.Process.Kill()
		}
		waitErr := cmd.Wait()
		switch {
		case ctx.Err() != nil:
			stream.err = ctx.Err()
		case readErr != nil:
			stream.err = fmt.Errorf("read tail: %w", readErr)
		case waitErr != nil:
			stream.err = fmt.Errorf("tail: %w: %s", waitErr, strings.TrimSpace(string(stderr)))
		}
	}()
	return stream, nil
}

// Keep a bounded diagnostic even when tail emits repeated rotation warnings.
type errorSummary []byte

func (s *errorSummary) Write(p []byte) (int, error) {
	*s = append(*s, p[:min(len(p), 1024-len(*s))]...)
	return len(p), nil
}
