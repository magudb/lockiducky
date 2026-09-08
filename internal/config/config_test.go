package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The whole point of dropping viper was that snake_case keys silently failed to
// bind. Every one of them is pinned here.
func TestLoadFile_ReadsEverySnakeCaseKey(t *testing.T) {
	path := write(t, `
device:
  mac: "00:00:5E:00:53:01"
  name: "Test phone"
ping:
  interval: 7s
  timeout: 900ms
  failure_threshold: 4
lock_delay: 45s
lock:
  command: "true"
  is_locked_command: "echo yes"
`)

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}

	if cfg.Device.MAC != "00:00:5E:00:53:01" {
		t.Errorf("device.mac = %q", cfg.Device.MAC)
	}
	if cfg.Device.Name != "Test phone" {
		t.Errorf("device.name = %q", cfg.Device.Name)
	}
	if cfg.Ping.Interval.D() != 7*time.Second {
		t.Errorf("ping.interval = %v, want 7s", cfg.Ping.Interval)
	}
	if cfg.Ping.Timeout.D() != 900*time.Millisecond {
		t.Errorf("ping.timeout = %v, want 900ms", cfg.Ping.Timeout)
	}
	if cfg.Ping.FailureThreshold != 4 {
		t.Errorf("ping.failure_threshold = %d, want 4", cfg.Ping.FailureThreshold)
	}
	if cfg.LockDelay.D() != 45*time.Second {
		t.Errorf("lock_delay = %v, want 45s", cfg.LockDelay)
	}
	if cfg.Lock.Command != "true" {
		t.Errorf("lock.command = %q", cfg.Lock.Command)
	}
	if cfg.Lock.IsLockedCommand != "echo yes" {
		t.Errorf("lock.is_locked_command = %q", cfg.Lock.IsLockedCommand)
	}
}

func TestLoadFile_AppliesDefaults(t *testing.T) {
	cfg, err := LoadFile(write(t, "device:\n  mac: \"00:00:5E:00:53:01\"\n"))
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	want := defaults()
	if cfg.Ping.Interval != want.Ping.Interval ||
		cfg.Ping.Timeout != want.Ping.Timeout ||
		cfg.Ping.FailureThreshold != want.Ping.FailureThreshold ||
		cfg.LockDelay != want.LockDelay {
		t.Errorf("defaults not applied: %+v", cfg)
	}
}

func TestLoadFile_RejectsUnknownKey(t *testing.T) {
	_, err := LoadFile(write(t, "device:\n  mac: \"00:00:5E:00:53:01\"\nfailure_treshold: 3\n"))
	if err == nil {
		t.Fatal("a misspelled key should be an error, not silence")
	}
	if !strings.Contains(err.Error(), "failure_treshold") {
		t.Errorf("error should name the offending key, got: %v", err)
	}
}

func TestLoadFile_Missing(t *testing.T) {
	_, err := LoadFile(filepath.Join(t.TempDir(), "absent.yaml"))
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestLoadFile_BadDuration(t *testing.T) {
	_, err := LoadFile(write(t, "device:\n  mac: \"00:00:5E:00:53:01\"\nping:\n  interval: 5\n"))
	if err == nil {
		t.Fatal("a bare number is not a duration and should fail")
	}
}

func TestTemplateIsValidOnceAMACIsSet(t *testing.T) {
	body := strings.Replace(string(Template), `mac: ""`, `mac: "00:00:5E:00:53:01"`, 1)
	if _, err := LoadFile(write(t, body)); err != nil {
		t.Fatalf("the shipped template must load: %v", err)
	}
}

func TestValidate(t *testing.T) {
	valid := func() Config {
		c := defaults()
		c.Device.MAC = "00:00:5E:00:53:01"
		return c
	}

	base := valid()
	if err := base.Validate(); err != nil {
		t.Fatalf("defaults should validate: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"no MAC", func(c *Config) { c.Device.MAC = "" }},
		{"interval under a second", func(c *Config) { c.Ping.Interval = Duration(500 * time.Millisecond) }},
		{"timeout under 100ms", func(c *Config) { c.Ping.Timeout = Duration(50 * time.Millisecond) }},
		{"timeout not less than interval", func(c *Config) { c.Ping.Timeout = c.Ping.Interval }},
		{"threshold below one", func(c *Config) { c.Ping.FailureThreshold = 0 }},
		{"negative lock delay", func(c *Config) { c.LockDelay = Duration(-time.Second) }},
		{"away interval below interval", func(c *Config) { c.Ping.AwayInterval = Duration(time.Second) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := valid()
			tt.mutate(&c)
			if err := c.Validate(); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

// A config written before `inhibit` existed must still get the protection, or
// upgrading would silently start locking people out of their remote sessions.
func TestLoadFile_RemoteSessionInhibitDefaultsOn(t *testing.T) {
	path := write(t, `
device:
  mac: "00:00:5E:00:53:01"
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if !cfg.Inhibit.RemoteSession {
		t.Error("inhibit.remote_session should default to true when the key is absent")
	}
	if cfg.Inhibit.Command != "" {
		t.Errorf("inhibit.command = %q, want empty", cfg.Inhibit.Command)
	}
}

func TestLoadFile_ReadsTheInhibitSection(t *testing.T) {
	path := write(t, `
device:
  mac: "00:00:5E:00:53:01"
inhibit:
  remote_session: false
  command: "pgrep -x obs"
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.Inhibit.RemoteSession {
		t.Error("inhibit.remote_session: false was not applied")
	}
	if cfg.Inhibit.Command != "pgrep -x obs" {
		t.Errorf("inhibit.command = %q", cfg.Inhibit.Command)
	}
}

// A config written before `away_interval` existed must still get the backoff:
// without it an absent phone is paged every 5s forever, and a controller that
// is paging cannot answer anything else trying to pair or connect.
func TestLoadFile_AwayIntervalDefaultsToTheBackoff(t *testing.T) {
	path := write(t, `
device:
  mac: "00:00:5E:00:53:01"
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if got, want := cfg.Ping.AwayInterval.D(), 30*time.Second; got != want {
		t.Errorf("ping.away_interval = %s, want %s when the key is absent", got, want)
	}
}

// Setting it to zero is how the backoff is turned off, so it must survive
// validation rather than being read as "below interval".
func TestLoadFile_AwayIntervalZeroDisablesTheBackoff(t *testing.T) {
	path := write(t, `
device:
  mac: "00:00:5E:00:53:01"
ping:
  away_interval: 0s
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.Ping.AwayInterval != 0 {
		t.Errorf("ping.away_interval = %s, want 0", cfg.Ping.AwayInterval)
	}
}
