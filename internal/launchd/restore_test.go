package launchd

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRestoreAllCombinationsAndExactOrder(t *testing.T) {
	target := SystemTarget("foo")
	for _, tc := range []struct {
		name             string
		enabled, running bool
		actions          []string
	}{
		{"enabled running", true, true, []string{"status", "is-enabled", "enable", "start", "status", "is-enabled"}},
		{"disabled running", false, true, []string{"status", "is-enabled", "start", "status", "is-enabled", "disable", "status", "is-enabled"}},
		{"enabled stopped", true, false, []string{"status", "is-enabled", "stop", "enable", "status", "is-enabled"}},
		{"disabled stopped", false, false, []string{"status", "is-enabled", "stop", "disable", "status", "is-enabled"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := NewFake()
			state := StateRunning
			if tc.running {
				state = StateStopped
			}
			f.SetTarget(target, &Status{Enabled: !tc.enabled, State: state})
			record := RestoreRecord{Target: target, WasEnabled: tc.enabled, WasRunning: tc.running, PlistPath: "/Library/LaunchDaemons/foo.plist"}
			got, err := RestoreVerified(t.Context(), f, record)
			require.NoError(t, err)
			require.Equal(t, tc.enabled, got.Enabled)
			require.Equal(t, tc.running, got.State == StateRunning)
			var expected []Call
			for _, action := range tc.actions {
				call := Call{Action: action, Target: target}
				if action == "start" {
					call.PlistPath = record.PlistPath
				}
				expected = append(expected, call)
			}
			require.Equal(t, expected, f.Calls())
			require.NoError(t, f.Restore(record))
			require.Equal(t, append(expected, Call{Action: "status", Target: target}, Call{Action: "is-enabled", Target: target}), f.Calls())
		})
	}
}

func TestRestoreRejectsUnknownBeforeMutation(t *testing.T) {
	target := UserTarget("demo")
	record := RestoreRecord{Target: target, WasRunning: true, PlistPath: "/demo.plist"}
	for _, step := range []string{"status", "is-enabled", "unknown", "invalid", "domain"} {
		t.Run(step, func(t *testing.T) {
			f := NewFake()
			r := record
			switch step {
			case "status":
				f.StatusErr = errors.New("unreadable")
			case "is-enabled":
				f.EnabledErr = errors.New("permission denied")
			case "unknown":
				f.SetTarget(target, &Status{State: StateUnknown})
			case "invalid":
				f.SetTarget(target, &Status{State: StateInvalid})
			case "domain":
				r.Target.Domain = 99
			}
			err := f.Restore(r)
			require.Error(t, err)
			for _, call := range f.Calls() {
				require.Contains(t, []string{"status", "is-enabled"}, call.Action)
			}
		})
	}
}

func TestRestoreMutationAndVerificationFailures(t *testing.T) {
	target := UserTarget("demo")
	for _, tc := range []struct {
		step             string
		running, enabled bool
		completed        []string
	}{
		{"enable", true, true, nil},
		{"start", true, true, []string{"enable"}},
		{"stop", false, false, nil},
		{"disable", true, false, []string{"start"}},
		{"verify", true, false, []string{"start"}},
	} {
		t.Run(tc.step, func(t *testing.T) {
			f := NewFake()
			initial := StateStopped
			if !tc.running {
				initial = StateRunning
			}
			f.SetTarget(target, &Status{State: initial, Enabled: !tc.enabled})
			r := RestoreRecord{Target: target, WasRunning: tc.running, WasEnabled: tc.enabled, PlistPath: "/demo.plist"}
			failure := errors.New("injected")
			queries := 0
			f.Before = func(action string, _ Target) error {
				if action == "status" {
					queries++
				}
				if action == tc.step || tc.step == "verify" && queries == 2 && action == "status" {
					return failure
				}
				return nil
			}
			_, err := RestoreVerified(t.Context(), f, r)
			require.ErrorIs(t, err, failure)
			var detail *RestoreError
			require.ErrorAs(t, err, &detail)
			require.Equal(t, tc.step, detail.Step)
			require.Equal(t, tc.completed, detail.Completed)
			if tc.step == "verify" {
				require.Empty(t, f.DisLog)
			}
		})
	}
}

func TestRestoreNoChangeNeverDisablesOrRetriesStart(t *testing.T) {
	target := UserTarget("demo")
	f := NewFake()
	f.NoChange = true
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := RestoreVerified(ctx, f, RestoreRecord{Target: target, WasRunning: true, PlistPath: "/demo.plist"})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Equal(t, []string{"user/demo /demo.plist"}, f.StartLog)
	require.Empty(t, f.DisLog)
}

func TestRestoreInterruptedMutationReadsBackWithoutRetry(t *testing.T) {
	f := NewFake()
	target := SystemTarget("demo")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.Before = func(action string, tgt Target) error {
		if action == "disable" {
			f.SetTarget(tgt, &Status{State: StateStopped, Enabled: false})
			cancel()
			return context.Canceled
		}
		return nil
	}
	st, err := RestoreVerified(ctx, f, RestoreRecord{Target: target})
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, st.Known())
	require.False(t, st.Enabled)
	require.Equal(t, []Call{
		{Action: "status", Target: target}, {Action: "is-enabled", Target: target},
		{Action: "disable", Target: target},
		{Action: "status", Target: target}, {Action: "is-enabled", Target: target},
	}, f.Calls())
}

func TestRestoreUsesPostStartEnabledReading(t *testing.T) {
	f := NewFake()
	target := UserTarget("demo")
	f.SetTarget(target, &Status{State: StateStopped, Enabled: false})
	f.Before = func(action string, tgt Target) error {
		if action == "start" {
			f.SetTarget(tgt, &Status{State: StateStopped, Enabled: true})
		}
		return nil
	}
	require.NoError(t, f.Restore(RestoreRecord{Target: target, WasRunning: true, PlistPath: "/demo.plist"}))
	require.Equal(t, []string{"user/demo"}, f.DisLog)
}

func TestRestoreWaitingJobCanStartWithoutReload(t *testing.T) {
	f := NewFake()
	target := UserTarget("demo")
	f.SetTarget(target, &Status{State: StateStopped, Loaded: true, Enabled: true})
	queries := 0
	f.Before = func(action string, tgt Target) error {
		if action == "status" {
			queries++
			if queries == 3 {
				f.SetTarget(tgt, &Status{State: StateRunning, Enabled: true, PID: 23})
			}
		}
		return nil
	}
	st, err := RestoreVerified(t.Context(), f, RestoreRecord{Target: target, WasRunning: true, PlistPath: "/demo.plist"})
	require.NoError(t, err)
	require.Equal(t, 23, st.PID)
	require.Empty(t, f.StartLog)
	require.Empty(t, f.RestLog)
	require.Equal(t, []string{"user/demo"}, f.DisLog)
}

func TestRestoreNoChangeDoesNotVerifyIfStopIneffective(t *testing.T) {
	f := NewFake()
	target := UserTarget("demo")
	f.SetTarget(target, &Status{State: StateRunning, Enabled: true, PID: 23})
	f.NoChange = true
	st, err := RestoreVerified(t.Context(), f, RestoreRecord{Target: target, WasEnabled: true})
	require.ErrorContains(t, err, "expected running=false")
	require.Equal(t, StateRunning, st.State)
}

func TestFakeLoadedStartLeavesWaitingJobLoaded(t *testing.T) {
	f := NewFake()
	target := UserTarget("demo")
	f.SetTarget(target, &Status{State: StateStopped, Loaded: true, Enabled: true})
	require.NoError(t, f.Start(target, "/demo.plist"))
	st, err := f.Status(target)
	require.NoError(t, err)
	require.True(t, st.Loaded)
	require.Equal(t, StateStopped, st.State)
}
