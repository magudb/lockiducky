package inhibit

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"lockiducky/internal/config"
)

func TestNoChecksMeansNoReason(t *testing.T) {
	i := &Inhibitor{}
	if got := i.Reason(); got != "" {
		t.Errorf("Reason() = %q on an empty inhibitor, want empty", got)
	}
	if len(i.Reasons()) != 0 {
		t.Errorf("Reasons() = %v, want none", i.Reasons())
	}
}

func TestCommandExitingZeroHoldsOffALock(t *testing.T) {
	i := New(config.Inhibit{Command: "true"})
	if got := i.Reason(); got == "" {
		t.Error("a command exiting 0 should hold off a lock")
	}
}

func TestCommandExitingNonZeroDoesNot(t *testing.T) {
	i := New(config.Inhibit{Command: "false"})
	if got := i.Reason(); got != "" {
		t.Errorf("Reason() = %q for a command exiting 1, want empty", got)
	}
}

// A command that cannot be run at all must not wedge locking off forever - the
// safe direction for a broken detector is to let the screen lock.
func TestUnrunnableCommandDoesNotHoldOffALock(t *testing.T) {
	i := New(config.Inhibit{Command: "definitely-not-a-real-command-9f3a"})
	if got := i.Reason(); got != "" {
		t.Errorf("Reason() = %q for an unrunnable command, want empty", got)
	}
}

func TestBlankCommandIsNotACheck(t *testing.T) {
	i := New(config.Inhibit{Command: "   "})
	if len(i.Reasons()) != 0 {
		t.Errorf("whitespace should not register a check, got %v", i.Reasons())
	}
}

// The daemon calls this on every tick, so a check that blocks would stall the
// watcher. Anything slower than the probe timeout must be abandoned, not waited
// on, and abandoning it means "no reason to hold off".
func TestASlowCommandIsAbandonedRatherThanWaitedOn(t *testing.T) {
	i := New(config.Inhibit{Command: "sleep 30"})

	start := time.Now()
	got := i.Reason()
	elapsed := time.Since(start)

	if got != "" {
		t.Errorf("Reason() = %q for a timed-out probe, want empty", got)
	}
	if elapsed > probeTimeout+2*time.Second {
		t.Errorf("probe took %v, want it abandoned near %v", elapsed, probeTimeout)
	}
}

// Autodetection depends on what is installed, so assert only the invariant: the
// remote-session check is registered exactly when its tool is available, and
// turning it off never registers it.
func TestRemoteSessionAutodetection(t *testing.T) {
	on := New(config.Inhibit{RemoteSession: true})
	wantDetected := onPath("wayvncctl")
	if got := len(on.Reasons()) > 0; got != wantDetected {
		t.Errorf("remote-session check registered = %v, wayvncctl present = %v", got, wantDetected)
	}

	off := New(config.Inhibit{RemoteSession: false})
	if len(off.Reasons()) != 0 {
		t.Errorf("remote_session: false still registered %v", off.Reasons())
	}
}

// Whatever the machine has, asking must be quick and must not panic.
func TestReasonIsCheapAndSafeOnThisMachine(t *testing.T) {
	i := New(config.Inhibit{RemoteSession: true})
	start := time.Now()
	_ = i.Reason()
	if elapsed := time.Since(start); elapsed > probeTimeout+2*time.Second {
		t.Errorf("probing took %v, too slow for a tick", elapsed)
	}
}

// shimWayvncctl puts a fake wayvncctl at the front of PATH that prints body on
// stdout and exits with code. This pins the detection against the real shape of
// `wayvncctl -j client-list` output without needing a VNC client to connect.
func shimWayvncctl(t *testing.T, body string, code int) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\ncat <<'EOF'\n" + body + "\nEOF\nexit " + itoa(code) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "wayvncctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func itoa(i int) string { return strconv.Itoa(i) }

func TestWayvncDetection(t *testing.T) {
	// The shape wayvnc actually prints for an attached client.
	oneClient := `[
  {
    "id": "0x5601e9d0b2a0",
    "address": "192.168.1.42",
    "username": null,
    "seat": "seat0"
  }
]`
	twoClients := `[
  {"id": "0x1", "address": "192.168.1.42", "username": null, "seat": "seat0"},
  {"id": "0x2", "address": "10.8.0.3", "username": null, "seat": "seat0"}
]`

	tests := []struct {
		name     string
		body     string
		exit     int
		wantHeld bool
	}{
		{"no clients", "[]", 0, false},
		{"one client", oneClient, 0, true},
		{"two clients", twoClients, 0, true},
		// wayvnc down, restarting or unreachable: nobody is watching remotely,
		// which is exactly when locking is the right thing to do.
		{"wayvnc unreachable", "", 1, false},
		{"garbage output", "not json at all", 0, false},
		{"empty output", "", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shimWayvncctl(t, tt.body, tt.exit)

			i := New(config.Inhibit{RemoteSession: true})
			if len(i.Reasons()) != 1 {
				t.Fatalf("the shim should have been detected, reasons = %v", i.Reasons())
			}

			got := i.Reason() != ""
			if got != tt.wantHeld {
				t.Errorf("held off = %v, want %v", got, tt.wantHeld)
			}
			if tt.wantHeld && i.Reason() != "a VNC client is connected" {
				t.Errorf("reason = %q", i.Reason())
			}
		})
	}
}
