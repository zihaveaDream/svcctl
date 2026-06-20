package discover

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
)

// fakeLAGDir creates a temp dir mimicking ~/Library/LaunchAgents with the
// given plist filenames copied from testdata.
func fakeLAGDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range files {
		src := filepath.Join("testdata", name)
		dst := filepath.Join(dir, name)
		data, err := os.ReadFile(src)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(dst, data, 0o644))
	}
	return dir
}

func TestScan_ReturnsAllPlists(t *testing.T) {
	dir := fakeLAGDir(t, "com.r3d.hysteria.plist", "com.r3d.xray.plist")
	// Drop in a non-r3d plist; Scan no longer filters by prefix.
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "com.apple.foo.plist"),
		[]byte(`<?xml version="1.0"?><plist><dict></dict></plist>`),
		0o644,
	))

	plists, err := Scan(dir)
	require.NoError(t, err)
	require.Len(t, plists, 3)

	labels := []string{}
	for _, p := range plists {
		labels = append(labels, p.Label)
	}
	sort.Strings(labels)
	// com.apple.foo has neither Label nor ProgramArguments, so its Label is "".
	assert.Equal(t, []string{"", "com.r3d.hysteria", "com.r3d.xray"}, labels)
}

func TestScanAll_AggregatesAndSkipsMissing(t *testing.T) {
	dirA := fakeLAGDir(t, "com.r3d.hysteria.plist")
	dirB := fakeLAGDir(t, "com.r3d.xray.plist")
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	plists, err := ScanAll([]string{dirA, missing, dirB})
	require.NoError(t, err)
	require.Len(t, plists, 2)

	labels := []string{plists[0].Label, plists[1].Label}
	sort.Strings(labels)
	assert.Equal(t, []string{"com.r3d.hysteria", "com.r3d.xray"}, labels)
}

func TestMerge_OverridesFromConfig(t *testing.T) {
	plists := []*Plist{
		{
			Label:      "com.r3d.hysteria",
			Program:    "/Users/r3d/App/hysteria/hysteria",
			Args:       []string{"client", "-c", "/Users/r3d/App/hysteria/helen.yaml"},
			StdoutLog:  "/Users/r3d/Library/Logs/hysteria.log",
			StderrLog:  "/Users/r3d/Library/Logs/hysteria.err.log",
			ConfigPath: "/Users/r3d/App/hysteria/helen.yaml",
			Source:     "/fake/com.r3d.hysteria.plist",
		},
	}
	cfg := &config.Config{
		Services: []config.Service{
			{
				Label:       "com.r3d.hysteria",
				Display:     "Hysteria",
				Description: "Custom proxy service",
				Ports:       []int{1080},
				Proxy:       "socks5://127.0.0.1:1080",
				ConfigPath:  "/override/path.yaml",
			},
		},
	}

	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	s := svcs[0]
	assert.Equal(t, "Hysteria", s.Display)
	assert.Equal(t, "Custom proxy service", s.Description)
	assert.Equal(t, []int{1080}, s.Ports)
	assert.Equal(t, "socks5://127.0.0.1:1080", s.Proxy)
	assert.Equal(t, "/override/path.yaml", s.ConfigPath, "config override wins")
	assert.True(t, s.Registered, "label present in config -> registered")
	assert.Equal(t, "user", s.Target.Domain.String())
}

func TestMerge_PlistOnly_AutoDisplay(t *testing.T) {
	plists := []*Plist{{Label: "com.r3d.foo", Program: "/x"}}
	cfg := &config.Config{}

	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	assert.Equal(t, "foo", svcs[0].Display, "auto display from last label segment")
	assert.False(t, svcs[0].Registered, "plist-only -> not registered")
}

func TestMerge_GenericLaunchdNamesKeepUsefulContext(t *testing.T) {
	plists := []*Plist{{
		Label:   "com.netease.uuremote.agent",
		Program: "/Applications/UURemote.app/Contents/MacOS/UURemoteService",
		Source:  "/Library/LaunchAgents/com.netease.uuremote.agent.plist",
	}}
	cfg := &config.Config{}

	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	assert.Equal(t, "uuremote agent", svcs[0].Display)
	assert.Contains(t, svcs[0].Description, "网易 UU")
}

func TestMerge_ConfigOnly_MarksMissing(t *testing.T) {
	cfg := &config.Config{
		Services: []config.Service{{Label: "com.r3d.gone", Display: "Gone"}},
	}
	svcs := Merge(nil, cfg)
	require.Len(t, svcs, 1)
	assert.True(t, svcs[0].Missing)
	assert.True(t, svcs[0].Registered, "config-listed labels are registered")
}

func TestMerge_ExcludePrefixesDropsPlistOnly(t *testing.T) {
	plists := []*Plist{
		{Label: "com.r3d.hysteria", Program: "/x", Source: "/x.plist"},
		{Label: "com.apple.dock", Program: "/y", Source: "/y.plist"},
		{Label: "homebrew.mxcl.postgres", Program: "/z", Source: "/z.plist"},
	}
	cfg := &config.Config{
		ExcludePrefixes: []string{"com.apple.", "homebrew.mxcl."},
	}
	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	assert.Equal(t, "com.r3d.hysteria", svcs[0].Label)
}

func TestMerge_SystemDaemonTarget(t *testing.T) {
	plists := []*Plist{
		{Label: "com.netease.uuremote.daemon", Program: "/x", Source: "/Library/LaunchDaemons/com.netease.uuremote.daemon.plist"},
	}
	cfg := &config.Config{}

	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	assert.Equal(t, "system", svcs[0].Target.Domain.String())
}

func TestMerge_ExcludePrefixesDoesNotDropRegistered(t *testing.T) {
	// A user might legitimately register a com.apple.* label; config wins.
	plists := []*Plist{
		{Label: "com.apple.special", Program: "/x", Source: "/x.plist"},
	}
	cfg := &config.Config{
		ExcludePrefixes: []string{"com.apple."},
		Services: []config.Service{
			{Label: "com.apple.special", Display: "Special"},
		},
	}
	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	assert.Equal(t, "Special", svcs[0].Display)
	assert.True(t, svcs[0].Registered)
}
