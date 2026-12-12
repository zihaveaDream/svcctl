package discover

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"svcctl/internal/config"
	"svcctl/internal/launchd"
)

// Service is the merged view used by the UI.
type Service struct {
	Label       string
	Display     string
	Description string
	Program     string
	Args        []string
	WorkDir     string
	StdoutLog   string
	StderrLog   string
	ConfigPath  string
	Ports       []int
	Proxy       string
	PlistPath   string
	Target      launchd.Target
	Registered  bool   // label is present in config.Services
	Missing     bool   // config entry exists but plist absent
	LoadError   string // plist parse failed
	Sources     []string
	Ambiguous   bool // registered label matches more than one domain
	Warning     string
}

// Scan returns all *.plist files in dir, parsed best-effort.
// Files that fail to parse are returned with LoadError captured.
func Scan(dir string) ([]*Plist, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*Plist
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".plist") {
			continue
		}
		full := filepath.Join(dir, name)
		p, err := ParsePlist(full)
		if err != nil {
			out = append(out, &Plist{
				Source: full,
				Label:  "", // unknown
			})
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// ScanAll scans each directory and aggregates results.
// Missing directories are skipped silently; other read errors propagate.
func ScanAll(dirs []string) ([]*Plist, error) {
	var out []*Plist
	for _, d := range dirs {
		ps, err := Scan(d)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) || errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		out = append(out, ps...)
	}
	return out, nil
}

// Merge combines scanned plists with config entries. Config metadata
// (display/ports/proxy/config_path) overrides plist-derived values.
// Plist-only entries matching cfg.ExcludePrefixes are dropped; entries
// explicitly registered in cfg.Services are always kept.
func Merge(plists []*Plist, cfg *config.Config) []*Service {
	registered := map[string]bool{}
	if cfg != nil {
		for _, c := range cfg.Services {
			registered[c.Label] = true
		}
	}

	byLabel := map[string]*Service{}

	for _, p := range plists {
		if p.Label == "" {
			continue
		}
		if !registered[p.Label] && hasExcludedPrefix(p.Label, cfg) {
			continue
		}
		s := &Service{
			Label:       p.Label,
			Display:     autoDisplay(p.Label),
			Description: describeService(p.Label, p.Program, p.Source),
			Program:     p.Program,
			Args:        p.Args,
			WorkDir:     p.WorkDir,
			StdoutLog:   p.StdoutLog,
			StderrLog:   p.StderrLog,
			ConfigPath:  p.ConfigPath,
			PlistPath:   p.Source,
			Target:      targetForPlist(p.Label, p.Source),
		}
		byLabel[p.Label] = s
	}

	if cfg != nil {
		for _, c := range cfg.Services {
			s, ok := byLabel[c.Label]
			if !ok {
				s = &Service{Label: c.Label, Missing: true, Target: launchd.UserTarget(c.Label)}
				byLabel[c.Label] = s
			}
			if c.Display != "" {
				s.Display = c.Display
			} else if s.Display == "" {
				s.Display = autoDisplay(c.Label)
			}
			if c.Description != "" {
				s.Description = c.Description
			}
			if len(c.Ports) > 0 {
				s.Ports = c.Ports
			}
			if c.Proxy != "" {
				s.Proxy = c.Proxy
			}
			if c.ConfigPath != "" {
				s.ConfigPath = c.ConfigPath
			}
		}
	}

	out := make([]*Service, 0, len(byLabel))
	for _, s := range byLabel {
		s.Registered = registered[s.Label]
		out = append(out, s)
	}
	// Stable order: alphabetical by display
	sortByDisplay(out)
	return out
}

func hasExcludedPrefix(label string, cfg *config.Config) bool {
	if cfg == nil {
		return false
	}
	for _, pfx := range cfg.ExcludePrefixes {
		if pfx != "" && strings.HasPrefix(label, pfx) {
			return true
		}
	}
	return false
}

func targetForPlist(label, path string) launchd.Target {
	if strings.Contains(path, "/Library/LaunchDaemons/") {
		return launchd.SystemTarget(label)
	}
	return launchd.UserTarget(label)
}

func sortByDisplay(svcs []*Service) {
	for i := 1; i < len(svcs); i++ {
		for j := i; j > 0 && strings.ToLower(svcs[j].Display) < strings.ToLower(svcs[j-1].Display); j-- {
			svcs[j], svcs[j-1] = svcs[j-1], svcs[j]
		}
	}
}
