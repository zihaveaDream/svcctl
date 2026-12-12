package discover

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/launchd"
)

func TestMerge_LegacyConfiguration(t *testing.T) {
	plists, err := Scan("testdata")
	require.NoError(t, err)
	for _, name := range []string{"minimal.toml", "full.toml"} {
		cfg, err := config.Read(filepath.Join("..", "config", "testdata", name))
		require.NoError(t, err)
		got := map[string]string{}
		for _, s := range Merge(plists, cfg) {
			got[s.Target.Key()] = s.ConfigPath
		}
		t.Logf("%s %v", name, got)
		want := map[string]string{"user/com.r3d.hysteria": "/Users/r3d/App/hysteria/helen.yaml", "user/com.r3d.xray": "/Users/r3d/App/Xray/config.json", "user/com.r3d.nc": ""}
		if name == "minimal.toml" {
			want["user/com.r3d.only"] = ""
		}
		require.Equal(t, want, got)
	}
}

func TestMerge_DomainIdentity(t *testing.T) {
	const label = "com.apple.demo"
	cfg := config.Defaults()
	cfg.Services = []config.Service{{Label: label, ConfigPath: "/override.yaml", Display: "custom", Description: "custom", Ports: []int{80}, Proxy: "http://localhost"}}
	user := &Plist{Label: label, Source: "/Library/LaunchAgents/demo.plist", ConfigPath: "/user.yaml"}
	system := &Plist{Label: label, Source: "/Library/LaunchDaemons/demo.plist", ConfigPath: "/system.yaml"}
	for _, ps := range [][]*Plist{{user, system}, {system, user}} {
		services := Merge(ps, cfg)
		require.Len(t, services, 2)
		for i, s := range services {
			require.Equal(t, []launchd.Target{launchd.SystemTarget(label), launchd.UserTarget(label)}[i], s.Target)
			require.Equal(t, []string{"/system.yaml", "/user.yaml"}[i], s.ConfigPath)
			require.True(t, s.Registered)
			require.True(t, s.Ambiguous)
			require.NotEmpty(t, s.Warning)
			require.NotEqual(t, "custom", s.Display)
			require.NotEqual(t, "custom", s.Description)
			require.Empty(t, s.Ports)
			require.Empty(t, s.Proxy)
		}
	}
}

func TestMerge_SourceConflict(t *testing.T) {
	ps := []*Plist{{Label: "alpha", Source: "/one/alpha.plist"}, {Label: "alpha", Source: "/two/alpha.plist"}, {Label: "alpha", Source: "/one/./alpha.plist"}}
	for _, input := range [][]*Plist{ps, {ps[2], ps[1], ps[0]}} {
		ss := Merge(input, config.Defaults())
		require.Len(t, ss, 1)
		require.Equal(t, []string{"/one/alpha.plist", "/two/alpha.plist"}, ss[0].Sources)
		for _, path := range ss[0].Sources {
			require.Contains(t, ss[0].LoadError, path)
		}
	}
	ss := Merge([]*Plist{ps[0], ps[2]}, config.Defaults())
	require.Len(t, ss, 1)
	require.Empty(t, ss[0].LoadError)
	require.Len(t, ss[0].Sources, 1)
}

func TestMerge_CustomDomainChange(t *testing.T) {
	s := Merge([]*Plist{{Label: "alpha", Source: "/custom/Library/LaunchDaemons/demo.plist"}}, nil)[0]
	require.Equal(t, launchd.UserTarget("alpha"), s.Target)
	require.Contains(t, s.LoadError, s.PlistPath)
}

func TestMerge_DeterministicTies(t *testing.T) {
	ps := []*Plist{{Label: "org.a.Demo"}, {Label: "org.b.demo"}, {Label: "org.c.DEMO"}}
	for range 20 {
		ss := Merge(ps, nil)
		require.Len(t, ss, 3)
		require.Equal(t, []string{"org.a.Demo", "org.b.demo", "org.c.DEMO"}, []string{ss[0].Label, ss[1].Label, ss[2].Label})
		ps = append(ps[1:], ps[0])
	}
}

func TestParsePlist_ProgramOrArgs(t *testing.T) {
	dir := fakeLAGDir(t, "broken.plist")
	path := filepath.Join(dir, "demo.plist")
	for _, args := range []string{"", "<key>ProgramArguments</key><array><string>demo</string><string>--config=a b.yaml</string></array>"} {
		require.NoError(t, os.WriteFile(path, []byte(`<?xml version="1.0"?><plist><dict><key>Label</key><string>demo</string><key>Program</key><string>/bin/demo</string><key>WorkingDirectory</key><string>/work</string>`+args+"</dict></plist>"), 0600))
		p, err := ParsePlist(path)
		require.NoError(t, err)
		require.Equal(t, "/bin/demo", p.Program)
		if args != "" {
			require.Equal(t, []string{"demo", "--config=a b.yaml"}, p.Args)
			require.Equal(t, "/work/a b.yaml", p.ConfigPath)
		}
	}
}

func TestDetectConfigPath_FinalAssignment(t *testing.T) {
	path, warning := resolveConfigPath("demo", "", []string{"--config=/demo/config.yaml"})
	require.Empty(t, warning)
	require.Equal(t, "/demo/config.yaml", path)
	path, warning = resolveConfigPath("demo", "", []string{"run", "--config=/demo/config.yaml"})
	require.Empty(t, warning)
	require.Equal(t, "/demo/config.yaml", path)
}

func BenchmarkReviewMerge(b *testing.B) {
	for _, n := range []int{10, 100, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			cfg := config.Defaults()
			ps := make([]*Plist, n)
			for i := range ps {
				ps[i] = &Plist{Label: fmt.Sprintf("org.example.Service%04d", i)}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = Merge(ps, cfg)
			}
		})
	}
}

func TestLoad_MixedDiagnostics(t *testing.T) {
	dir := fakeLAGDir(t, "com.r3d.hysteria.plist", "broken.plist")
	writePlist := func(name, body string) string {
		path := filepath.Join(dir, name+".plist")
		require.NoError(t, os.WriteFile(path, []byte(`<?xml version="1.0"?><plist><dict>`+body+"</dict></plist>"), 0600))
		return path
	}
	known := writePlist("incorrect-name", "<key>Label</key><string>invalid</string>")
	unknown := writePlist("missing-label", "<key>Program</key><string>demo</string>")
	good := writePlist("good", "<key>Label</key><string>working</string><key>Program</key><string>demo</string>")
	path := filepath.Join(dir, "config.toml")
	cfg := config.Defaults()
	cfg.ScanDirs = []string{dir}
	cfg.Services = []config.Service{{Label: "invalid"}, {Label: "broken"}}
	require.NoError(t, config.Write(path, cfg))
	got, services, err := Load(path)
	require.NoError(t, err)
	require.Len(t, services, 4)
	all := map[string]*Service{}
	for _, s := range services {
		all[s.Label] = s
	}
	require.True(t, all["working"].Operable())
	require.True(t, all["com.r3d.hysteria"].Operable())
	require.True(t, all["broken"].Missing)
	require.False(t, all["broken"].Operable())
	require.False(t, all["invalid"].Missing)
	require.False(t, all["invalid"].Operable())
	require.Contains(t, all["invalid"].LoadError, known)
	diagnostics := strings.Join(got.Warnings, "\n")
	for _, s := range []string{known, "invalid", unknown, "missing Label", "broken.plist"} {
		require.Contains(t, diagnostics, s)
	}
	require.NoError(t, ValidateSource(launchd.UserTarget("working"), good))
	require.Error(t, ValidateSource(launchd.SystemTarget("working"), good))
	require.Error(t, ValidateSource(launchd.UserTarget("different"), good))
	require.Error(t, ValidateSource(launchd.UserTarget("invalid"), known))
	require.Error(t, ValidateSource(launchd.UserTarget("working"), ""))
	require.Error(t, ValidateSource(launchd.UserTarget("working"), unknown))
	require.Error(t, ValidateSource(launchd.UserTarget("working"), filepath.Join(dir, "absent.plist")))
	cfg.ScanDirs = []string{path}
	require.NoError(t, config.Write(path, cfg))
	_, services, err = Load(path)
	require.Error(t, err)
	require.Nil(t, services)
	_, _, err = Load(filepath.Join(dir, "absent.toml"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestMerge_BuiltinAndUserDescription(t *testing.T) {
	p := &Plist{Label: "net.hysteria.agent", Source: "/users/agent.plist"}
	s := Merge([]*Plist{p}, nil)[0]
	require.Contains(t, s.DescriptionFor("zh"), "代理")
	require.Contains(t, s.DescriptionFor("en"), "proxy")
	s = Merge([]*Plist{p}, &config.Config{Services: []config.Service{{Label: p.Label, Description: "用户备注"}}})[0]
	require.Equal(t, "用户备注", s.DescriptionFor("en"))
	require.Equal(t, "用户备注", s.DescriptionFor("zh"))
}

func TestDiagnostics_ConfigOverride(t *testing.T) {
	ps := []*Plist{{Label: "agent", Source: "/my/agent.plist", Warning: "set config_path"}, {Source: "/broken.plist", LoadError: "/broken.plist: decode error"}}
	require.Equal(t, []string{"/my/agent.plist: set config_path", "/broken.plist: decode error"}, Diagnostics(ps))
	services := Merge(ps, &config.Config{Services: []config.Service{{Label: "agent", ConfigPath: "/override"}}})
	require.Len(t, services, 1)
	require.Equal(t, "/override", services[0].ConfigPath)
	require.Empty(t, services[0].Warning)
}

func TestMerge_BuiltinDetails(t *testing.T) {
	for _, tc := range []struct{ program, english, chinese string }{
		{"/Applications/Custom.app/Contents/MacOS/custom", "supplied by Custom", "来自 Custom"},
		{"/opt/bin/custom", "running custom", "运行 custom"},
	} {
		s := Merge([]*Plist{{Label: "org.example", Program: tc.program}}, nil)[0]
		require.Contains(t, s.DescriptionFor("en"), tc.english)
		require.Contains(t, s.DescriptionFor("zh"), tc.chinese)
	}
}

func TestMerge_DecoderErrorPreservesKnownLabel(t *testing.T) {
	const label = "org.example.demo"
	const identity = "<key>Label</key><string>" + label + "</string>"
	const invalid = "<key>ProgramArguments</key><string>wrong type</string>"
	for _, body := range []string{invalid + identity, identity + invalid} {
		dir := t.TempDir()
		good, bad := filepath.Join(dir, "good.plist"), filepath.Join(dir, "bad.plist")
		for path, fields := range map[string]string{good: identity + "<key>Program</key><string>/usr/bin/true</string>", bad: body} {
			require.NoError(t, os.WriteFile(path, []byte(`<?xml version="1.0"?><plist version="1.0"><dict>`+fields+"</dict></plist>"), 0600))
		}
		plists, err := Scan(dir)
		require.NoError(t, err)
		require.Len(t, plists, 2)
		services := Merge(plists, config.Defaults())
		require.Len(t, services, 1)
		require.False(t, services[0].Operable())
		require.Equal(t, []string{bad, good}, services[0].Sources)
		require.Contains(t, plists[0].LoadError, bad)
		require.Contains(t, plists[0].LoadError, label)
		require.Error(t, ValidateSource(launchd.UserTarget(label), bad))
	}
}
