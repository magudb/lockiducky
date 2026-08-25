package state

import (
	"os"
	"testing"
	"time"
)

// Both files live under directories the tests point at a temp dir, so nothing
// here touches the developer's real session.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
}

func TestPublishReadClear(t *testing.T) {
	isolate(t)

	if s, err := Read(); err != nil || s != nil {
		t.Fatalf("Read with no daemon = %v, %v; want nil, nil", s, err)
	}

	want := &State{
		UpdatedAt:           time.Now().Truncate(time.Second),
		StaleAfter:          Duration(15 * time.Second),
		DeviceMAC:           "00:00:5E:00:53:01",
		DeviceName:          "Phone",
		Present:             true,
		Latency:             Duration(23 * time.Millisecond),
		ConsecutiveFailures: 0,
	}
	if err := Publish(want); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	got, err := Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.DeviceMAC != want.DeviceMAC || got.Present != want.Present {
		t.Errorf("round trip lost data: %+v", got)
	}
	if got.Latency.D() != 23*time.Millisecond {
		t.Errorf("latency = %v, want 23ms", got.Latency)
	}
	if got.Stale() {
		t.Error("a state published just now should not be stale")
	}

	if err := Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if s, _ := Read(); s != nil {
		t.Error("Clear should make the daemon look absent")
	}
	if err := Clear(); err != nil {
		t.Errorf("Clear on an already-clear state should be a no-op, got %v", err)
	}
}

func TestStale(t *testing.T) {
	s := &State{UpdatedAt: time.Now().Add(-time.Minute), StaleAfter: Duration(15 * time.Second)}
	if !s.Stale() {
		t.Error("a minute-old state with a 15s window should be stale")
	}
}

// The daemon reads this every tick and the CLI writes it, so it has to be
// readable straight after a write and safe to toggle repeatedly.
func TestOverrideToggles(t *testing.T) {
	isolate(t)

	if Override() {
		t.Fatal("override should start off")
	}
	if err := SetOverride(true); err != nil {
		t.Fatalf("SetOverride(true): %v", err)
	}
	if !Override() {
		t.Fatal("override should be on")
	}
	if err := SetOverride(true); err != nil {
		t.Fatalf("setting it on twice should be fine: %v", err)
	}
	if err := SetOverride(false); err != nil {
		t.Fatalf("SetOverride(false): %v", err)
	}
	if Override() {
		t.Fatal("override should be off")
	}
	if err := SetOverride(false); err != nil {
		t.Fatalf("clearing it twice should be fine: %v", err)
	}
}

func TestPublishWritesPrivateFile(t *testing.T) {
	isolate(t)
	if err := Publish(&State{UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(Path())
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("state file mode = %o, want 600", perm)
	}
}
