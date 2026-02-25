// Package locker provides cross-platform screen lock/unlock functionality.
//
// It automatically detects the available screen locking mechanism (systemd,
// Cinnamon, GNOME, KDE, xdg-screensaver, etc.) and provides a unified interface
// for locking, unlocking, and checking lock status.
package locker

import (
	"fmt"
	"log"
	"runtime"
)

type Locker interface {
	Lock() error
	Unlock() error
	IsLocked() (bool, error)
	GetLockMethod() string
	PreventLock() error // Simulate activity to prevent screen lock
}

type SystemLocker struct {
	impl Locker
}

func NewSystemLocker() (*SystemLocker, error) {
	var impl Locker
	var err error

	switch runtime.GOOS {
	case "linux":
		impl, err = NewLinuxLocker()
	case "darwin":
		return nil, fmt.Errorf("macOS support not implemented yet")
	case "windows":
		return nil, fmt.Errorf("Windows support not implemented yet")
	default:
		return nil, fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create system locker: %w", err)
	}

	return &SystemLocker{impl: impl}, nil
}

func (s *SystemLocker) Lock() error {
	log.Println("Locking screen...")
	return s.impl.Lock()
}

func (s *SystemLocker) Unlock() error {
	log.Println("Unlocking screen...")
	return s.impl.Unlock()
}

func (s *SystemLocker) IsLocked() (bool, error) {
	return s.impl.IsLocked()
}

func (s *SystemLocker) GetLockMethod() string {
	return s.impl.GetLockMethod()
}

func (s *SystemLocker) PreventLock() error {
	return s.impl.PreventLock()
}

type LockEvent struct {
	Action    string // "lock" or "unlock"
	Reason    string // "proximity", "manual", "timeout"
	Timestamp int64
	RSSI      int
}

type LockState struct {
	IsLocked       bool
	ManualOverride bool
	LastAction     string
	LastReason     string
}

func (s *SystemLocker) GetState() (*LockState, error) {
	locked, err := s.IsLocked()
	if err != nil {
		return nil, err
	}

	return &LockState{
		IsLocked:       locked,
		ManualOverride: false, // NOTE: Override state not tracked - would need IPC/shared state
		LastAction:     "unknown",
		LastReason:     "unknown",
	}, nil
}
