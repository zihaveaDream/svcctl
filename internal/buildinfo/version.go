package buildinfo

import "strings"

// Version can be set at build time with -ldflags "-X svcctl/internal/buildinfo.Version=...".
var Version = "0.2.0"

func Short() string {
	return "v" + strings.TrimPrefix(Version, "v")
}

func String() string {
	return "svcctl " + Short()
}
