package power

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScheduled(t *testing.T) {
	f := filepath.Join(t.TempDir(), "scheduled")
	if s := Scheduled(f); s != (State{}) {
		t.Fatal(s)
	}
	os.WriteFile(f, []byte("USEC=1798330977058000\nWARN_WALL=1\nMODE=reboot\n"), 0o644)
	if s := Scheduled(f); s != (State{Reboot, 1798330977058}) {
		t.Fatal(s)
	}
}

func TestParseJobs(t *testing.T) {
	for out, want := range map[string]string{
		"": Service,
		"123 stevedore95.service restart running\n":                            Service,
		"9 stevedore95.service stop running\n12 reboot.target start waiting\n": Reboot,
		"9 stevedore95.service stop running\n12 poweroff.target start waiting": PowerOff,
	} {
		if got := parseJobs(out); got != want {
			t.Errorf("%q = %s", out, got)
		}
	}
}
