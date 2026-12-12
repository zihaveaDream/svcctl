package launchd

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQueryPreservesIndependentErrors(t *testing.T) {
	f := NewFake()
	target := UserTarget("foo")
	f.StatusErr = errors.New("print failure")
	st := Query(f, target)
	require.ErrorIs(t, st.StatusErr, f.StatusErr)
	require.Equal(t, StateUnknown, st.State)
	require.True(t, st.EnabledKnown)
	require.True(t, st.Enabled)
	require.ErrorIs(t, st.Known(), f.StatusErr)
	f.StatusErr = nil
	f.EnabledErr = errors.New("disabled table failure")
	st = Snapshot(f, []Target{target})[target.Key()]
	require.Equal(t, StateStopped, st.State)
	require.False(t, st.EnabledKnown)
	require.ErrorIs(t, st.Known(), f.EnabledErr)
}

func TestSnapshotTwoDomainsBoundedWorkers(t *testing.T) {
	targets := make([]Target, 0, 100)
	for i := range 50 {
		label := fmt.Sprintf("demo.%d", i)
		targets = append(targets, UserTarget(label), SystemTarget(label))
	}
	var mu sync.Mutex
	counts := make(map[string]int)
	var active, peak int
	gate := make(chan struct{})
	c := &realController{run: func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
		if name != "launchctl" || timeout != 3*time.Second {
			return nil, errors.New("unexpected invocation")
		}
		mu.Lock()
		counts[args[0]+" "+args[1]]++
		if args[0] == "print-disabled" {
			mu.Unlock()
			return []byte("disabled services = {}"), nil
		}
		active++
		peak = max(peak, active)
		if active == 4 && peak == 4 {
			select {
			case <-gate:
			default:
				close(gate)
			}
		}
		mu.Unlock()
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		mu.Lock()
		active--
		mu.Unlock()
		return []byte("state = running\npid = 25"), nil
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	states := Snapshot(WithContext(ctx, c), targets)
	require.Len(t, states, 100)
	require.Len(t, counts, 102)
	require.Equal(t, 1, counts["print-disabled system"])
	require.Equal(t, 1, counts["print-disabled gui/"+userID()])
	for _, target := range targets {
		require.NoError(t, states[target.Key()].Known())
		require.Equal(t, 1, counts["print "+targetName(target)])
	}
	require.Equal(t, 4, peak)
	t.Logf("100 targets, %d launchctl calls, peak %d print workers", len(counts), peak)
}

func TestRealQueriesValidateOutputAndCancellation(t *testing.T) {
	c := &realController{run: func(ctx context.Context, _ time.Duration, _ string, args ...string) ([]byte, error) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if args[0] == "print-disabled" {
			return []byte("bad output"), nil
		}
		return []byte("Could not find service"), errors.New("exit 1")
	}}
	target := UserTarget("demo")
	st := Query(c, target)
	require.Error(t, st.EnabledErr)
	require.False(t, st.EnabledKnown)
	require.Equal(t, StateStopped, st.State)
	require.False(t, st.Loaded)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	st = Query(WithContext(ctx, c), target)
	require.ErrorIs(t, st.StatusErr, context.Canceled)
	require.ErrorIs(t, st.EnabledErr, context.Canceled)
}
