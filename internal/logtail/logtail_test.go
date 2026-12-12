package logtail

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTail_StreamsAppendedLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.txt")
	require.NoError(t, os.WriteFile(path, []byte("first\nsecond\n"), 0o644))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, err := Start(ctx, path, 10)
	require.NoError(t, err)

	// Read existing tail
	var got []string
	timeout := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case line := <-ch:
			got = append(got, line)
		case <-timeout:
			t.Fatalf("only got %d lines: %v", len(got), got)
		}
	}
	assert.Equal(t, []string{"first", "second"}, got)

	// Append new line
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString("third\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	select {
	case line := <-ch:
		assert.Equal(t, "third", line)
	case <-time.After(3 * time.Second):
		t.Fatal("did not receive appended line")
	}
}

func TestTail_ContextCancelStopsStream(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.txt")
	require.NoError(t, os.WriteFile(path, []byte("x\n"), 0o644))

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := Start(ctx, path, 10)
	require.NoError(t, err)

	cancel()
	// Drain; channel should close shortly.
	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return // closed - good
			}
		case <-deadline:
			t.Fatal("channel not closed after cancel")
		}
	}
}

func TestTailLongLineContinues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.log")
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("中", 400000)+"\nnext\n"), 0600))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ch, err := Start(ctx, path, 200)
	require.NoError(t, err)
	select {
	case line, ok := <-ch:
		require.True(t, ok)
		require.True(t, strings.HasSuffix(line, "… [truncated]"))
		require.LessOrEqual(t, len(line), 1<<20)
		require.True(t, utf8.ValidString(line))
	case <-ctx.Done():
		t.Fatal("large line stalled")
	}
	select {
	case line := <-ch:
		require.Equal(t, "next", line)
	case <-ctx.Done():
		t.Fatal("missing line after long input")
	}
}
