package launchd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFake_Lifecycle(t *testing.T) {
	f := NewFake()
	f.Set("com.r3d.x", &Status{Label: "com.r3d.x", State: StateRunning, PID: 1234})

	st, err := f.Status("com.r3d.x")
	require.NoError(t, err)
	assert.Equal(t, StateRunning, st.State)

	require.NoError(t, f.Start("/x.plist"))
	require.NoError(t, f.Stop("com.r3d.x"))
	require.NoError(t, f.Restart("com.r3d.x"))

	assert.Equal(t, []string{"/x.plist"}, f.StartLog)
	assert.Equal(t, []string{"com.r3d.x"}, f.StopLog)
	assert.Equal(t, []string{"com.r3d.x"}, f.RestLog)
}

func TestFake_UnknownStatusIsStopped(t *testing.T) {
	f := NewFake()
	st, err := f.Status("com.r3d.absent")
	require.NoError(t, err)
	assert.Equal(t, StateStopped, st.State)
}
