package launchd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFake_Lifecycle(t *testing.T) {
	f := NewFake()
	f.Set("com.r3d.x", &Status{Label: "com.r3d.x", State: StateRunning, PID: 1234})
	target := UserTarget("com.r3d.x")

	st, err := f.Status(target)
	require.NoError(t, err)
	assert.Equal(t, StateRunning, st.State)

	require.NoError(t, f.Start(target, "/x.plist"))
	require.NoError(t, f.Stop(target))
	require.NoError(t, f.Restart(target))
	require.NoError(t, f.Disable(target))
	require.NoError(t, f.Enable(target))

	assert.Equal(t, []string{"user/com.r3d.x /x.plist"}, f.StartLog)
	assert.Equal(t, []string{"user/com.r3d.x"}, f.StopLog)
	assert.Equal(t, []string{"user/com.r3d.x"}, f.RestLog)
	assert.Equal(t, []string{"user/com.r3d.x"}, f.DisLog)
	assert.Equal(t, []string{"user/com.r3d.x"}, f.EnLog)
}

func TestFake_UnknownStatusIsStopped(t *testing.T) {
	f := NewFake()
	st, err := f.Status(UserTarget("com.r3d.absent"))
	require.NoError(t, err)
	assert.Equal(t, StateStopped, st.State)
}

func TestFake_RestoreDisabledButRunningStartsBeforeDisable(t *testing.T) {
	f := NewFake()
	target := SystemTarget("com.example.daemon")

	require.NoError(t, f.Restore(RestoreRecord{
		Target:     target,
		PlistPath:  "/Library/LaunchDaemons/com.example.daemon.plist",
		WasEnabled: false,
		WasRunning: true,
	}))

	assert.Equal(t, []string{"system/com.example.daemon /Library/LaunchDaemons/com.example.daemon.plist"}, f.StartLog)
	assert.Equal(t, []string{"system/com.example.daemon"}, f.DisLog)
}

func TestFakeCopiesBothDirectionsAndSeparatesDomains(t *testing.T) {
	f := NewFake()
	user, system := UserTarget("demo"), SystemTarget("demo")
	initial := &Status{State: StateRunning, PID: 42, Enabled: true}
	f.Set("demo", initial)
	initial.PID = 0
	userState, err := f.Status(user)
	require.NoError(t, err)
	require.Equal(t, 42, userState.PID)
	userState.PID = 33
	userState, err = f.Status(user)
	require.NoError(t, err)
	require.Equal(t, 42, userState.PID)
	systemState, err := f.Status(system)
	require.NoError(t, err)
	require.Zero(t, systemState.PID)
}

func TestFakeRestoreChecksPreconditionsAndFinalState(t *testing.T) {
	f := NewFake()
	target := UserTarget("demo")
	r := RestoreRecord{Target: target, WasEnabled: true, WasRunning: true}
	require.Error(t, f.Restore(r))
	require.Empty(t, f.EnLog)
	require.Empty(t, f.StartLog)
	r.PlistPath = "/demo.plist"
	require.NoError(t, f.Restore(r))
	got, err := f.Status(target)
	require.NoError(t, err)
	require.Equal(t, StateRunning, got.State)
	require.True(t, got.Loaded)
	require.NoError(t, f.Restore(r))
	require.Len(t, f.StartLog, 1)
}

func TestRestoreKeepsLoadedWaitingJob(t *testing.T) {
	f := NewFake()
	target := UserTarget("demo")
	f.Set("demo", &Status{State: StateStopped, Enabled: true, Loaded: true})
	require.NoError(t, f.Restore(RestoreRecord{Target: target, WasEnabled: true}))
	require.Empty(t, f.StopLog)
}
