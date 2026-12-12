package discover

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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
	LoadError   string // parsing, source conflict or domain mismatch
	Sources     []string
	Ambiguous   bool // registered label matches more than one domain
	Warning     string
	sortName    string
	builtin     *descriptionRule
	detail      string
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
			if p == nil {
				p = &Plist{Source: full}
			}
			p.LoadError = err.Error()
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

// Load is the common path for startup, reload and self-test. Missing
// configuration is intentionally handled at startup, never during reload.
func Load(path string) (*config.Config, []*Service, error) {
	cfg, err := config.Read(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read config %s: %w", path, err)
	}
	services, err := ScanConfig(cfg)
	if err != nil {
		return nil, nil, err
	}
	return cfg, services, nil
}

// ScanConfig appends diagnostics to a freshly read or default configuration.
func ScanConfig(cfg *config.Config) ([]*Service, error) {
	ps, err := ScanAll(cfg.ScanDirs)
	if err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}
	cfg.ScannedPlists = len(ps)
	services := Merge(ps, cfg)
	// Broken files must be reported even when filtered or missing a label.
	seen := make(map[string]bool)
	warn := func(message string) {
		if message != "" && !seen[message] {
			cfg.Warnings = append(cfg.Warnings, message)
			seen[message] = true
		}
	}
	for _, p := range ps {
		warn(p.LoadError)
	}
	for _, s := range services {
		warn(s.LoadError)
		warn(s.Warning)
	}
	return services, nil
}

// Diagnostics lists issues for --init, where there is no config to override
// a path inferred from an argument.
func Diagnostics(plists []*Plist) []string {
	var warnings []string
	for _, p := range plists {
		if p.LoadError != "" {
			warnings = append(warnings, p.LoadError)
		}
		if p.Warning != "" {
			warnings = append(warnings, p.Source+": "+p.Warning)
		}
	}
	return warnings
}

// Operable requires a single resolved source. A label registered across two
// domains remains usable because each row has its own unambiguous target.
func (s *Service) Operable() bool {
	return s != nil && !s.Missing && s.LoadError == "" && len(s.Sources) <= 1 &&
		s.PlistPath != "" && s.Label != "" && s.Target.WithDefaultLabel(s.Label).Label == s.Label &&
		(s.Target.Domain == launchd.DomainUser || s.Target.Domain == launchd.DomainSystem)
}

// ValidateSource checks the file again under the operation lock.
func ValidateSource(target launchd.Target, path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("invalid plist path %q", path)
	}
	if changedDomain(path) || targetForPlist(target.Label, path) != target {
		return fmt.Errorf("%s: source domain does not match %s", path, target.Key())
	}
	p, err := ParsePlist(path)
	if err != nil {
		return err
	}
	if p.Label != target.Label {
		return fmt.Errorf("%s: Label %q does not match %s", path, p.Label, target.Key())
	}
	return nil
}

// Merge groups by complete target. Labels are used only for configuration
// matching, after checking which domains actually contain each registration.
func Merge(plists []*Plist, cfg *config.Config) []*Service {
	var registrations []config.Service
	if cfg != nil {
		registrations = cfg.Services
	}
	registered := make(map[string]bool, len(registrations))
	for _, c := range registrations {
		registered[c.Label] = true
	}
	byKey := make(map[string]*Service, len(plists)+len(registrations))
	out := make([]*Service, 0, len(plists)+len(registrations))
	for _, p := range plists {
		isRegistered := registered[p.Label]
		if p.Label == "" || (!isRegistered && hasExcludedPrefix(p.Label, cfg)) {
			continue
		}
		source := p.Source
		if source != "" {
			source = filepath.Clean(source)
		}
		target := targetForPlist(p.Label, source)
		key := target.Key()
		if s := byKey[key]; s != nil {
			if !slices.Contains(s.Sources, source) {
				s.Sources = append(s.Sources, source)
			}
			continue
		}
		s := &Service{
			Label: p.Label, Display: autoDisplay(p.Label), Program: p.Program, Args: p.Args,
			WorkDir: p.WorkDir, StdoutLog: p.StdoutLog, StderrLog: p.StderrLog,
			ConfigPath: p.ConfigPath, PlistPath: source, Target: target, LoadError: p.LoadError,
			Registered: isRegistered,
		}
		if source != "" {
			s.Sources = []string{source}
			if changedDomain(source) {
				s.LoadError = source + ": custom directory now maps to the user domain; changes blocked"
			}
		}
		if p.Warning != "" {
			s.Warning = source + ": " + p.Warning
		}
		byKey[key] = s
		out = append(out, s)
	}

	for _, c := range registrations {
		user, system := byKey[launchd.UserTarget(c.Label).Key()], byKey[launchd.SystemTarget(c.Label).Key()]
		if user != nil && system != nil {
			for _, s := range []*Service{user, system} {
				s.Ambiguous = true
				s.Warning = strings.TrimSpace(s.Warning + " " + s.Target.Key() + ": multiple domains match this registration; overrides ignored")
			}
			continue
		}
		s := user
		if s == nil {
			s = system
		}
		if s == nil {
			s = &Service{Label: c.Label, Display: autoDisplay(c.Label), Missing: true, Registered: true, Target: launchd.UserTarget(c.Label)}
			out = append(out, s)
		}
		if c.Display != "" {
			s.Display = c.Display
		}
		s.Description = c.Description
		s.Ports = c.Ports
		s.Proxy = c.Proxy
		if c.ConfigPath != "" {
			s.ConfigPath, s.Warning = c.ConfigPath, ""
		}
	}

	for _, s := range out {
		if len(s.Sources) > 1 {
			slices.Sort(s.Sources)
			// Do not leak the metadata of whichever conflicting file came first.
			*s = Service{Label: s.Label, Display: s.Display, Target: s.Target, Registered: s.Registered,
				Sources: s.Sources, Ambiguous: s.Ambiguous, Warning: s.Warning,
				LoadError: fmt.Sprintf("%s: conflicting sources: %s", s.Target.Key(), strings.Join(s.Sources, ", "))}
		}
		if s.Description == "" && !s.Missing && s.LoadError == "" {
			s.builtin, s.detail = descriptionFor(s)
			s.Description = s.DescriptionFor("zh")
		}
		s.sortName = strings.ToLower(s.Display)
	}
	slices.SortFunc(out, func(a, b *Service) int {
		if n := cmp.Compare(a.sortName, b.sortName); n != 0 {
			return n
		}
		return cmp.Compare(a.Target.Key(), b.Target.Key())
	})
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
	if path != "" && filepath.Dir(path) == "/Library/LaunchDaemons" {
		return launchd.SystemTarget(label)
	}
	return launchd.UserTarget(label)
}

func changedDomain(path string) bool {
	return strings.Contains(path, "/Library/LaunchDaemons/") && filepath.Dir(path) != "/Library/LaunchDaemons"
}
