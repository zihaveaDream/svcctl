package discover

import (
	"fmt"
	"os"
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
}

type rawPlist struct {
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
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	if raw.Label == "" {
		return nil, fmt.Errorf("%s: missing Label", path)
	}
	if len(raw.ProgramArguments) == 0 {
		return nil, fmt.Errorf("%s: missing ProgramArguments", path)
	}

	p := &Plist{
		Label:     raw.Label,
		Program:   raw.ProgramArguments[0],
		Args:      raw.ProgramArguments[1:],
		WorkDir:   raw.WorkingDirectory,
		StdoutLog: raw.StandardOutPath,
		StderrLog: raw.StandardErrorPath,
		Source:    path,
	}
	p.ConfigPath = detectConfigPath(p.Args)
	return p, nil
}

// detectConfigPath looks for `-c`, `--config`, or `-config` followed by a path.
func detectConfigPath(args []string) string {
	for i := 0; i < len(args)-1; i++ {
		switch args[i] {
		case "-c", "--config", "-config":
			return args[i+1]
		}
		// also handle --config=/path
		if strings.HasPrefix(args[i], "--config=") {
			return strings.TrimPrefix(args[i], "--config=")
		}
	}
	return ""
}
