package locker

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
)

type LinuxLocker struct {
	method     string
	dbusConn   *dbus.Conn
	sessionBus bool
}

func NewLinuxLocker() (*LinuxLocker, error) {
	locker := &LinuxLocker{}

	// Try to determine the best locking method
	method, err := locker.detectLockMethod()
	if err != nil {
		return nil, err
	}

	locker.method = method

	// Initialize D-Bus connection if needed
	if method == "systemd" || method == "gnome" || method == "kde" {
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			return nil, fmt.Errorf("failed to connect to D-Bus session bus: %w", err)
		}
		locker.dbusConn = conn
		locker.sessionBus = true
	}

	return locker, nil
}

func (l *LinuxLocker) detectLockMethod() (string, error) {
	de := l.desktopEnvironment()

	// Check for Cinnamon screensaver first (common on Linux Mint)
	if l.commandExists("cinnamon-screensaver-command") && strings.Contains(strings.ToLower(de), "cinnamon") {
		return "cinnamon", nil
	}

	// Check for systemd loginctl
	if l.commandExists("loginctl") {
		return "systemd", nil
	}

	// Check for GNOME screensaver
	if l.commandExists("gnome-screensaver-command") {
		return "gnome", nil
	}

	// Check for KDE screenlocker
	if l.commandExists("qdbus") && strings.Contains(strings.ToUpper(de), "KDE") {
		return "kde", nil
	}

	// Check for xdg-screensaver
	if l.commandExists("xdg-screensaver") {
		return "xdg", nil
	}

	// Check for i3lock
	if l.commandExists("i3lock") {
		return "i3lock", nil
	}

	// Check for xscreensaver
	if l.commandExists("xscreensaver-command") {
		return "xscreensaver", nil
	}

	return "", fmt.Errorf("no supported screen locker found")
}

func (l *LinuxLocker) commandExists(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

func (l *LinuxLocker) desktopEnvironment() string {
	if de := os.Getenv("XDG_CURRENT_DESKTOP"); de != "" {
		return de
	}
	if de := os.Getenv("DESKTOP_SESSION"); de != "" {
		return de
	}
	return ""
}

func (l *LinuxLocker) Lock() error {
	switch l.method {
	case "cinnamon":
		return l.lockWithCinnamon()
	case "systemd":
		return l.lockWithSystemd()
	case "gnome":
		return l.lockWithGnome()
	case "kde":
		return l.lockWithKDE()
	case "xdg":
		return l.lockWithXdg()
	case "i3lock":
		return l.lockWithI3lock()
	case "xscreensaver":
		return l.lockWithXscreensaver()
	default:
		return fmt.Errorf("unsupported lock method: %s", l.method)
	}
}

func (l *LinuxLocker) Unlock() error {
	// Note: Most screen lockers don't support programmatic unlock
	// This is intentional for security reasons
	switch l.method {
	case "cinnamon":
		return l.unlockWithCinnamon()
	case "systemd":
		return l.unlockWithSystemd()
	case "gnome":
		return fmt.Errorf("GNOME screensaver doesn't support programmatic unlock")
	case "kde":
		return fmt.Errorf("KDE screenlocker doesn't support programmatic unlock")
	case "xdg":
		return fmt.Errorf("xdg-screensaver doesn't support programmatic unlock")
	case "i3lock":
		return fmt.Errorf("i3lock doesn't support programmatic unlock")
	case "xscreensaver":
		return l.unlockWithXscreensaver()
	default:
		return fmt.Errorf("unsupported unlock method: %s", l.method)
	}
}

func (l *LinuxLocker) IsLocked() (bool, error) {
	switch l.method {
	case "cinnamon":
		return l.isLockedCinnamon()
	case "systemd":
		return l.isLockedSystemd()
	case "gnome":
		return l.isLockedGnome()
	case "kde":
		return l.isLockedKDE()
	case "xscreensaver":
		return l.isLockedXscreensaver()
	default:
		// For methods that don't support status checking, assume unlocked
		return false, nil
	}
}

func (l *LinuxLocker) GetLockMethod() string {
	return l.method
}

// Systemd loginctl methods
func (l *LinuxLocker) lockWithSystemd() error {
	cmd := exec.Command("loginctl", "lock-session")
	return cmd.Run()
}

func (l *LinuxLocker) unlockWithSystemd() error {
	cmd := exec.Command("loginctl", "unlock-session")
	return cmd.Run()
}

func (l *LinuxLocker) isLockedSystemd() (bool, error) {
	// Try loginctl command first (more reliable)
	if locked, err := l.isLockedWithLoginctl(); err == nil {
		return locked, nil
	}

	// Fallback to D-Bus if loginctl fails
	return l.isLockedSystemdDBus()
}

func (l *LinuxLocker) isLockedWithLoginctl() (bool, error) {
	cmd := exec.Command("loginctl", "show-session", "auto", "-p", "LockedHint")
	output, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("loginctl command failed: %w", err)
	}

	outputStr := strings.TrimSpace(string(output))
	if strings.Contains(outputStr, "LockedHint=yes") {
		return true, nil
	} else if strings.Contains(outputStr, "LockedHint=no") {
		return false, nil
	}

	return false, fmt.Errorf("unexpected loginctl output: %s", outputStr)
}

func (l *LinuxLocker) isLockedSystemdDBus() (bool, error) {
	// Query session state via D-Bus (fallback method)
	if l.dbusConn == nil {
		return false, fmt.Errorf("D-Bus connection not available")
	}

	obj := l.dbusConn.Object("org.freedesktop.login1", "/org/freedesktop/login1")
	call := obj.Call("org.freedesktop.login1.Manager.GetSession", 0, "auto")
	if call.Err != nil {
		return false, call.Err
	}

	var sessionPath dbus.ObjectPath
	if err := call.Store(&sessionPath); err != nil {
		return false, err
	}

	sessionObj := l.dbusConn.Object("org.freedesktop.login1", sessionPath)
	variant, err := sessionObj.GetProperty("org.freedesktop.login1.Session.LockedHint")
	if err != nil {
		return false, err
	}

	locked, ok := variant.Value().(bool)
	if !ok {
		return false, fmt.Errorf("unexpected property type")
	}

	return locked, nil
}

// Cinnamon methods
func (l *LinuxLocker) lockWithCinnamon() error {
	cmd := exec.Command("cinnamon-screensaver-command", "--lock")
	return cmd.Run()
}

func (l *LinuxLocker) unlockWithCinnamon() error {
	cmd := exec.Command("cinnamon-screensaver-command", "--deactivate")
	return cmd.Run()
}

func (l *LinuxLocker) isLockedCinnamon() (bool, error) {
	cmd := exec.Command("cinnamon-screensaver-command", "--query")
	output, err := cmd.Output()
	if err != nil {
		return false, err
	}

	// Cinnamon returns "The screensaver is active" or "The screensaver is inactive"
	return strings.Contains(string(output), "is active"), nil
}

// GNOME methods
func (l *LinuxLocker) lockWithGnome() error {
	cmd := exec.Command("gnome-screensaver-command", "--lock")
	return cmd.Run()
}

func (l *LinuxLocker) isLockedGnome() (bool, error) {
	cmd := exec.Command("gnome-screensaver-command", "--query")
	output, err := cmd.Output()
	if err != nil {
		return false, err
	}

	return strings.Contains(string(output), "is active"), nil
}

// KDE methods
func (l *LinuxLocker) lockWithKDE() error {
	cmd := exec.Command("qdbus", "org.kde.screensaver", "/ScreenSaver", "Lock")
	return cmd.Run()
}

func (l *LinuxLocker) isLockedKDE() (bool, error) {
	cmd := exec.Command("qdbus", "org.kde.screensaver", "/ScreenSaver", "GetActive")
	output, err := cmd.Output()
	if err != nil {
		return false, err
	}

	return strings.TrimSpace(string(output)) == "true", nil
}

// XDG methods
func (l *LinuxLocker) lockWithXdg() error {
	cmd := exec.Command("xdg-screensaver", "lock")
	return cmd.Run()
}

// i3lock methods
func (l *LinuxLocker) lockWithI3lock() error {
	// Run i3lock in background to avoid blocking
	cmd := exec.Command("i3lock", "-c", "000000")
	return cmd.Start()
}

// XScreenSaver methods
func (l *LinuxLocker) lockWithXscreensaver() error {
	cmd := exec.Command("xscreensaver-command", "-lock")
	return cmd.Run()
}

func (l *LinuxLocker) unlockWithXscreensaver() error {
	cmd := exec.Command("xscreensaver-command", "-deactivate")
	return cmd.Run()
}

func (l *LinuxLocker) isLockedXscreensaver() (bool, error) {
	cmd := exec.Command("xscreensaver-command", "-time")
	output, err := cmd.Output()
	if err != nil {
		return false, err
	}

	return strings.Contains(string(output), "screen locked"), nil
}

func (l *LinuxLocker) Close() error {
	if l.dbusConn != nil {
		return l.dbusConn.Close()
	}
	return nil
}

// PreventLock simulates user activity to prevent the screen from locking
func (l *LinuxLocker) PreventLock() error {
	// Try xdotool first (most common)
	if l.commandExists("xdotool") {
		// Move mouse by 1 pixel and back to prevent screensaver
		cmd := exec.Command("xdotool", "mousemove_relative", "--", "1", "0")
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("xdotool failed: %w", err)
		}
		cmd = exec.Command("xdotool", "mousemove_relative", "--", "-1", "0")
		return cmd.Run()
	}

	// Try xdg-screensaver reset as fallback
	if l.commandExists("xdg-screensaver") {
		cmd := exec.Command("xdg-screensaver", "reset")
		return cmd.Run()
	}

	return fmt.Errorf("no activity simulation tool available (install xdotool)")
}
