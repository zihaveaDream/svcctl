package buildinfo

import "testing"

func TestVersionDisplay(t *testing.T) {
	original := Version
	t.Cleanup(func() { Version = original })
	for _, v := range []string{"0.2.1", "v0.2.1"} {
		Version = v
		if Short() != "v0.2.1" || String() != "svcctl v0.2.1" {
			t.Errorf("unexpected version %q / %q", Short(), String())
		}
	}
}
