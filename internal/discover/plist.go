package discover

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"howett.net/plist"
)

type Plist struct {
	Label      string
	Program    string
	Args       []string
	WorkDir    string
	StdoutLog  string
	StderrLog  string
	ConfigPath string // auto-detected from -c / --config / -config
	Source     string // file path
	LoadError  string // parse error; available even when the label is unknown
	Warning    string // configuration argument cannot safely be used for editing
}

type rawPlist struct {
	Program           string   `plist:"Program"`
	Label             string   `plist:"Label"`
	ProgramArguments  []string `plist:"ProgramArguments"`
	WorkingDirectory  string   `plist:"WorkingDirectory"`
	StandardOutPath   string   `plist:"StandardOutPath"`
	StandardErrorPath string   `plist:"StandardErrorPath"`
}

// ParsePlist reads one launchd plist file.
func ParsePlist(path string) (*Plist, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var raw rawPlist
	dec := plist.NewDecoder(f)
	if err := dec.Decode(&raw); err != nil {
		// A type mismatch can abort before the decoder reaches Label. Decode
		// just the identity from the same open file so a broken second source
		// still blocks changes to an otherwise valid service.
		var identity struct {
			Label string `plist:"Label"`
		}
		if _, seekErr := f.Seek(0, 0); seekErr == nil && plist.NewDecoder(f).Decode(&identity) == nil && strings.TrimSpace(identity.Label) != "" {
			return &Plist{Source: path, Label: identity.Label}, fmt.Errorf("decode %s (%s): %w", path, identity.Label, err)
		}
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	if strings.TrimSpace(raw.Label) == "" {
		return nil, fmt.Errorf("%s: missing Label", path)
	}
	program, args := raw.Program, raw.ProgramArguments
	if program == "" && len(args) > 0 {
		program, args = args[0], args[1:]
	}
	if strings.TrimSpace(program) == "" {
		return &Plist{Source: path, Label: raw.Label}, fmt.Errorf("%s (%s): missing Program and executable in ProgramArguments", path, raw.Label)
	}

	p := &Plist{
		Label:     raw.Label,
		Program:   program,
		Args:      args,
		WorkDir:   raw.WorkingDirectory,
		StdoutLog: raw.StandardOutPath,
		StderrLog: raw.StandardErrorPath,
		Source:    path,
	}
	p.ConfigPath, p.Warning = resolveConfigPath(p.Program, p.WorkDir, p.Args)
	return p, nil
}

// configArgument finds the first usable argument, including a final assignment.
// A missing value must never turn the next option into an editor path.
func configArgument(args []string) (value string, flag string) {
	for i, arg := range args {
		if path, ok := strings.CutPrefix(arg, "--config="); ok {
			flag = "--config"
			if strings.TrimSpace(path) != "" {
				return path, flag
			}
			continue
		}
		switch arg {
		case "-c", "-config", "--config":
			flag = arg
			if i+1 < len(args) && strings.TrimSpace(args[i+1]) != "" && !strings.HasPrefix(args[i+1], "-") {
				return args[i+1], flag
			}
		}
	}
	return "", flag
}

func resolveConfigPath(program, dir string, args []string) (string, string) {
	value, flag := configArgument(args)
	if flag == "" {
		return "", ""
	}
	warn := "cannot infer a configuration file from " + flag + "; set config_path"
	if flag == "-c" && commandText(program, args) {
		return "", warn
	}
	if value == "" || strings.ContainsAny(value, ";|&<>$`\r\n") || strings.HasPrefix(value, "~") {
		return "", warn
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value), ""
	}
	if !filepath.IsAbs(dir) || (strings.ContainsAny(value, " \t") && !strings.Contains(value, "/") && filepath.Ext(value) == "") {
		return "", warn
	}
	return filepath.Join(dir, value), ""
}

// commandText recognizes interpreter -c arguments even when launchd starts
// env first. An ambiguous env invocation requires an explicit config_path.
func commandText(program string, args []string) bool {
	for filepath.Base(program) == "env" {
		if len(args) == 0 {
			return true
		}
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "-i" || arg == "-" || arg == "--" || arg == "--ignore-environment":
			continue
		case arg == "-u" || arg == "-P" || arg == "-C" || arg == "--unset" || arg == "--chdir":
			if len(args) == 0 {
				return true
			}
			args = args[1:]
		case strings.HasPrefix(arg, "-"):
			return true
		case strings.Contains(arg, "="):
			continue
		default:
			program = arg
		}
	}
	name := filepath.Base(program)
	switch name {
	case "sh", "zsh", "bash", "ksh", "fish", "dash", "csh", "tcsh", "python", "python2", "python3", "perl", "ruby", "node":
		return true
	}
	return strings.HasPrefix(name, "python3.") || strings.HasPrefix(name, "python2.")
}
