// Package locker locks the screen and reports whether it is locked.
//
// There is deliberately no Unlock: Omarchy 4's lock screen is a Quickshell
// ext-session-lock surface gated on PAM, with no programmatic way out. Coming
// back cancels a pending lock; once locked, you authenticate.
package locker

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"lockiducky/internal/config"
)

// Locker runs a shell command to lock, and another to ask whether the screen is
// locked. A command that prints anything containing "true" or "yes" means locked.
type Locker struct {
	method    string
	lockCmd   string
	statusCmd string
}

// New picks a locking backend. Explicit config wins; otherwise Omarchy's shell
// is preferred over logind, because Omarchy 4's lock screen does not implement
// the logind lock protocol and would ignore loginctl entirely.
func New(cfg config.Lock) (*Locker, error) {
	l := &Locker{
		method:    "config",
		lockCmd:   strings.TrimSpace(cfg.Command),
		statusCmd: strings.TrimSpace(cfg.IsLockedCommand),
	}
	if l.lockCmd != "" {
		return l, nil
	}

	switch {
	case onPath("omarchy-system-lock"):
		l.method = "omarchy"
		l.lockCmd = "omarchy-system-lock"
	case onPath("loginctl"):
		l.method = "loginctl"
		l.lockCmd = "loginctl lock-session"
	default:
		return nil, errors.New("no screen locker found: install Omarchy or systemd, " +
			"or set lock.command in the config")
	}

	// Asking is detected separately from locking: Omarchy 3 locks through
	// omarchy-system-lock but has no omarchy-shell to ask, and only Omarchy 4's
	// Quickshell lock knows its own state.
	if l.statusCmd == "" {
		switch {
		case onPath("omarchy-shell"):
			l.statusCmd = "omarchy-shell lock isLocked"
		case onPath("loginctl"):
			l.statusCmd = "loginctl show-session auto -p LockedHint"
		}
	}

	return l, nil
}

// Method names the backend in use, for logs and `lockiducky status`.
func (l *Locker) Method() string { return l.method }

// Lock locks the screen.
func (l *Locker) Lock() error {
	if _, err := run(l.lockCmd); err != nil {
		return fmt.Errorf("lock command %q: %w", l.lockCmd, err)
	}
	return nil
}

// IsLocked reports whether the screen is currently locked. It returns false
// with no error when no status command is configured, since not knowing is not
// a failure the caller can act on.
func (l *Locker) IsLocked() (bool, error) {
	if l.statusCmd == "" {
		return false, nil
	}
	out, err := run(l.statusCmd)
	if err != nil {
		return false, fmt.Errorf("lock status command %q: %w", l.statusCmd, err)
	}
	out = strings.ToLower(out)
	return strings.Contains(out, "true") || strings.Contains(out, "yes"), nil
}

func run(command string) (string, error) {
	out, err := exec.Command("sh", "-c", command).Output() //nolint:gosec // operator-supplied command
	return strings.TrimSpace(string(out)), err
}

func onPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
