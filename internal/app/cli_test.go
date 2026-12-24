package app

import (
	"strings"
	"testing"
)

func TestCLIWithoutTerminal(t *testing.T) {
	const version = "1.2.3"
	t.Setenv("PATH", "")
	for _, tc := range []struct{ flag, want string }{
		{"--version", "silk " + version}, {"-v", "silk " + version}, {"--help", "Usage"}, {"-h", "Usage"},
	} {
		var out strings.Builder
		if err := Run([]string{tc.flag}, &out, version); err != nil || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%s: %v %q", tc.flag, err, out.String())
		}
	}
	if err := Run([]string{"--unknown"}, &strings.Builder{}, version); err == nil {
		t.Fatal("accepted unknown flag")
	}
}

func TestMissingTailscale(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	inv := discover(t.Context(), config{})
	if inv.err == nil || !strings.Contains(inv.err.Error(), "Tailscale CLI") {
		t.Fatal(inv.err)
	}
}
