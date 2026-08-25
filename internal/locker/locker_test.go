package locker

import (
	"testing"

	"lockiducky/internal/config"
)

func TestNew_PrefersExplicitConfig(t *testing.T) {
	l, err := New(config.Lock{Command: "  true  ", IsLockedCommand: "echo true"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if l.Method() != "config" {
		t.Errorf("method = %q, want %q", l.Method(), "config")
	}
	if l.lockCmd != "true" {
		t.Errorf("lock command should be trimmed, got %q", l.lockCmd)
	}
}

// Autodetection depends on what is installed, so only assert the invariant:
// whatever it picks, it must come with a way to lock.
func TestNew_AutodetectYieldsALockCommand(t *testing.T) {
	l, err := New(config.Lock{})
	if err != nil {
		t.Skipf("no locker available on this machine: %v", err)
	}
	if l.lockCmd == "" {
		t.Errorf("method %q was detected without a lock command", l.Method())
	}
	if l.Method() != "omarchy" && l.Method() != "loginctl" {
		t.Errorf("unexpected autodetected method %q", l.Method())
	}
}

func TestLock(t *testing.T) {
	l, err := New(config.Lock{Command: "true"})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Lock(); err != nil {
		t.Errorf("Lock: %v", err)
	}

	failing, err := New(config.Lock{Command: "exit 3"})
	if err != nil {
		t.Fatal(err)
	}
	if err := failing.Lock(); err == nil {
		t.Error("a failing lock command should surface an error")
	}
}

func TestIsLocked(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    bool
	}{
		{"omarchy prints true", "echo true", true},
		{"omarchy prints false", "echo false", false},
		{"loginctl locked", "echo LockedHint=yes", true},
		{"loginctl unlocked", "echo LockedHint=no", false},
		{"mixed case", "echo TRUE", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, err := New(config.Lock{Command: "true", IsLockedCommand: tt.command})
			if err != nil {
				t.Fatal(err)
			}
			got, err := l.IsLocked()
			if err != nil {
				t.Fatalf("IsLocked: %v", err)
			}
			if got != tt.want {
				t.Errorf("IsLocked() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Not knowing is not an error the daemon can act on.
func TestIsLockedWithoutAStatusCommand(t *testing.T) {
	l := &Locker{method: "config", lockCmd: "true"}
	locked, err := l.IsLocked()
	if err != nil || locked {
		t.Errorf("IsLocked() = %v, %v; want false, nil", locked, err)
	}
}

func TestIsLockedPropagatesCommandFailure(t *testing.T) {
	l, err := New(config.Lock{Command: "true", IsLockedCommand: "exit 4"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.IsLocked(); err == nil {
		t.Error("a failing status command should surface an error")
	}
}
