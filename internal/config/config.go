// Package config loads LockiDucky's YAML configuration.
//
// The config file is owned by the user: LockiDucky reads it and never rewrites
// it, so hand-written comments and formatting survive. `lockiducky init` writes
// the annotated template in configs/default.yaml on first run.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	yaml "go.yaml.in/yaml/v3"
)

// Template is the annotated default config written by `lockiducky init`.
//
//go:embed default.yaml
var Template []byte

// ErrNotFound is returned by Load when no config file exists yet.
var ErrNotFound = errors.New("no config file found")

// Duration is a time.Duration that reads as "5s" / "500ms" in YAML.
type Duration time.Duration

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	var s string
	if err := node.Decode(&s); err != nil {
		return fmt.Errorf("duration must be a string like \"5s\": %w", err)
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

// D returns the value as a time.Duration.
func (d Duration) D() time.Duration { return time.Duration(d) }

func (d Duration) String() string { return time.Duration(d).String() }

type Device struct {
	MAC  string `yaml:"mac"`
	Name string `yaml:"name"`
}

type Ping struct {
	Interval Duration `yaml:"interval"`
	// AwayInterval is the slowest the daemon will ping once the device is
	// confirmed away and the screen is already locked. Between Interval and
	// AwayInterval the wait doubles on every unanswered tick.
	//
	// Backing off matters for more than power: a page that finds nobody home
	// occupies the controller for the whole page timeout, and while it pages it
	// is not scanning, so a 5s poll against an absent device leaves the adapter
	// unable to answer anything else trying to pair or connect. Zero disables
	// the backoff and pings at Interval throughout.
	AwayInterval     Duration `yaml:"away_interval"`
	Timeout          Duration `yaml:"timeout"`
	FailureThreshold int      `yaml:"failure_threshold"`
}

// Lock overrides how the screen is locked. Empty fields fall back to
// autodetection (see internal/locker).
type Lock struct {
	Command         string `yaml:"command"`
	IsLockedCommand string `yaml:"is_locked_command"`
}

// Inhibit lists conditions that hold off an automatic lock while they last.
// They suppress locking, not pinging, so the bar keeps telling the truth about
// where the device is while one is in force.
type Inhibit struct {
	// RemoteSession holds off locking while a remote-desktop client is
	// attached. It is on by default because over a remote session the device is
	// with the user rather than the machine, so "away" is not evidence that
	// anybody has left. Autodetected, so it costs nothing on a machine with no
	// remote-desktop server installed.
	RemoteSession bool `yaml:"remote_session"`
	// Command holds off locking whenever it exits 0. Runs through `sh -c` on
	// every tick, so keep it cheap.
	Command string `yaml:"command"`
}

type Config struct {
	Device    Device   `yaml:"device"`
	Ping      Ping     `yaml:"ping"`
	LockDelay Duration `yaml:"lock_delay"`
	Lock      Lock     `yaml:"lock"`
	Inhibit   Inhibit  `yaml:"inhibit"`
}

func defaults() Config {
	return Config{
		Ping: Ping{
			Interval:         Duration(5 * time.Second),
			AwayInterval:     Duration(30 * time.Second),
			Timeout:          Duration(2 * time.Second),
			FailureThreshold: 3,
		},
		LockDelay: Duration(30 * time.Second),
		// Absent from the config means on: a config written before this option
		// existed should still not lock a remote session out of its own screen.
		Inhibit: Inhibit{RemoteSession: true},
	}
}

// Path returns the config file location, honouring $XDG_CONFIG_HOME.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "lockiducky", "config.yaml"), nil
}

// Load reads and validates the config file. It returns ErrNotFound if the file
// does not exist yet, so callers can point the user at `lockiducky init`.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	return LoadFile(path)
}

// LoadFile reads and validates a config file at an explicit path.
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is the user's own config
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w at %s", ErrNotFound, path)
		}
		return nil, err
	}

	cfg := defaults()
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true) // typos in the config are errors, not silence
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &cfg, nil
}

// Init writes the annotated default config if none exists. It reports the path
// and whether it created the file.
func Init() (path string, created bool, err error) {
	path, err = Path()
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(path); err == nil {
		return path, false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", false, err
	}
	if err := os.WriteFile(path, Template, 0o600); err != nil {
		return "", false, err
	}
	return path, true, nil
}

func (c *Config) Validate() error {
	if c.Device.MAC == "" {
		return errors.New("device.mac is required")
	}
	if c.Ping.Interval.D() < time.Second {
		return errors.New("ping.interval must be at least 1s")
	}
	if c.Ping.Timeout.D() < 100*time.Millisecond {
		return errors.New("ping.timeout must be at least 100ms")
	}
	if c.Ping.Timeout.D() >= c.Ping.Interval.D() {
		return fmt.Errorf("ping.timeout (%s) must be less than ping.interval (%s)",
			c.Ping.Timeout, c.Ping.Interval)
	}
	if c.Ping.AwayInterval != 0 && c.Ping.AwayInterval.D() < c.Ping.Interval.D() {
		return fmt.Errorf("ping.away_interval (%s) must not be less than ping.interval (%s)",
			c.Ping.AwayInterval, c.Ping.Interval)
	}
	if c.Ping.FailureThreshold < 1 {
		return errors.New("ping.failure_threshold must be at least 1")
	}
	if c.LockDelay.D() < 0 {
		return errors.New("lock_delay must not be negative")
	}
	return nil
}
