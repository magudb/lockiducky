// Package state carries the daemon's live view of the world to the other
// commands.
//
// The daemon is the only process that opens an L2CAP socket. It publishes what
// it sees to a small JSON file under $XDG_RUNTIME_DIR; `lockiducky status` and
// the bar widget read that file. Nothing else pings, so the phone is not woken
// twice and the bar needs no elevated capability.
//
// Manual override lives in its own file under $XDG_STATE_HOME so that toggling
// it never rewrites the user's commented config, and so the daemon picks it up
// on the next tick without a restart.
package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// State is what the daemon publishes each tick.
type State struct {
	UpdatedAt  time.Time `json:"updated_at"`
	StaleAfter Duration  `json:"stale_after"`
	DeviceMAC  string    `json:"device_mac"`
	DeviceName string    `json:"device_name"`
	Present    bool      `json:"present"`
	// Seen is false until the device answers for the first time since the daemon
	// started. Until then nothing will lock, so a wrong address or a missing
	// capability is a state worth showing rather than silence.
	Seen                bool     `json:"seen"`
	Latency             Duration `json:"latency"`
	ConsecutiveFailures int      `json:"consecutive_failures"`
	Locked              bool     `json:"locked"`
	Override            bool     `json:"override"`
	// InhibitedBy names the condition holding off an automatic lock right now -
	// "a VNC client is connected" and the like - and is empty when nothing is.
	// Unlike Override it is not a setting the user toggled, so it is reported
	// separately: one is a decision, the other is a circumstance.
	InhibitedBy string `json:"inhibited_by,omitempty"`
	// LockAt is set while a lock is pending; zero otherwise.
	LockAt    time.Time `json:"lock_at,omitzero"`
	LastError string    `json:"last_error,omitempty"`
}

// Duration marshals as a human string ("1.2s") instead of a nanosecond count.
type Duration time.Duration

func (d Duration) D() time.Duration { return time.Duration(d) }
func (d Duration) String() string   { return time.Duration(d).String() }
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	*d = Duration(parsed)
	return nil
}

// Stale reports whether the daemon has stopped publishing.
func (s *State) Stale() bool {
	return time.Since(s.UpdatedAt) > s.StaleAfter.D()
}

func runtimeDir() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "lockiducky")
	}
	return filepath.Join(os.TempDir(), "lockiducky-"+strconv.Itoa(os.Getuid()))
}

func stateDir() (string, error) {
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "lockiducky"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "lockiducky"), nil
}

// Path is the file the daemon publishes to.
func Path() string { return filepath.Join(runtimeDir(), "state.json") }

// Publish atomically writes the daemon's current view.
func Publish(s *State) error {
	if err := os.MkdirAll(runtimeDir(), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return writeAtomic(Path(), data, 0o600)
}

// Clear removes the published state, so readers report the daemon as down.
func Clear() error {
	if err := os.Remove(Path()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Read returns the daemon's published state. It returns nil, nil when the
// daemon has never run or has shut down cleanly.
func Read() (*State, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", Path(), err)
	}
	return &s, nil
}

// OverridePath is the marker file whose existence pauses automatic locking.
func OverridePath() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "override"), nil
}

// Override reports whether automatic locking is currently paused.
func Override() bool {
	path, err := OverridePath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// SetOverride pauses or resumes automatic locking. The daemon notices on its
// next tick.
func SetOverride(on bool) error {
	path, err := OverridePath()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeAtomic(path, nil, 0o600)
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once the rename succeeds

	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
