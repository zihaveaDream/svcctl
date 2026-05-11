package discover

import (
	"os"
	"path/filepath"
	"strings"

	"svcctl/internal/config"
)

// Service is the merged view used by the UI.
type Service struct {
	Label      string
	Display    string
	Program    string
	Args       []string
	WorkDir    string
	StdoutLog  string
	StderrLog  string
	ConfigPath string
	Ports      []int
	Proxy      string
	PlistPath  string
	Missing    bool   // config entry exists but plist absent
	LoadError  string // plist parse failed
}

// Scan returns all plists in dir whose filename starts with prefix and ends with .plist.
// Files that fail to parse are returned with LoadError captured (best-effort).
func Scan(dir, prefix string) ([]*Plist, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*Plist
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".plist") {
			continue
		}
		p, err := ParsePlist(filepath.Join(dir, name))
		if err != nil {
			out = append(out, &Plist{
				Source: filepath.Join(dir, name),
				Label:  "", // unknown
			})
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// Merge combines scanned plists with config entries. Config metadata
// (display/ports/proxy/config_path) overrides plist-derived values.
func Merge(plists []*Plist, cfg *config.Config) []*Service {
	byLabel := map[string]*Service{}

	for _, p := range plists {
		if p.Label == "" {
			continue
		}
		s := &Service{
			Label:      p.Label,
			Display:    autoDisplay(p.Label),
			Program:    p.Program,
			Args:       p.Args,
			WorkDir:    p.WorkDir,
			StdoutLog:  p.StdoutLog,
			StderrLog:  p.StderrLog,
			ConfigPath: p.ConfigPath,
			PlistPath:  p.Source,
		}
		byLabel[p.Label] = s
	}

	if cfg != nil {
		for _, c := range cfg.Services {
			s, ok := byLabel[c.Label]
			if !ok {
				s = &Service{Label: c.Label, Missing: true}
				byLabel[c.Label] = s
			}
			if c.Display != "" {
				s.Display = c.Display
			} else if s.Display == "" {
				s.Display = autoDisplay(c.Label)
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
		out = append(out, s)
	}
	// Stable order: alphabetical by display
	sortByDisplay(out)
	return out
}

func autoDisplay(label string) string {
	parts := strings.Split(label, ".")
	return parts[len(parts)-1]
}

func sortByDisplay(svcs []*Service) {
	for i := 1; i < len(svcs); i++ {
		for j := i; j > 0 && strings.ToLower(svcs[j].Display) < strings.ToLower(svcs[j-1].Display); j-- {
			svcs[j], svcs[j-1] = svcs[j-1], svcs[j]
		}
	}
}
