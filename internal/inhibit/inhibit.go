// Package inhibit answers one question per tick: is there a reason not to lock
// the screen right now, even though the device has walked away?
//
// The case that forces this to exist is a remote session. Over VNC the phone is
// wherever the user is, which is by definition not next to the machine, so
// presence reads "away" while somebody is plainly working. Locking then is
// worse than rude on Omarchy 4: the lock plugin blanks the output a few seconds
// after any lock, and wayvnc pauses frame capture on a dark output with no
// resume path, so the remote client is left attached to a black screen for the
// rest of the session and cannot be recovered without a shell on the box.
//
// An inhibit suppresses locking, not pinging. The daemon keeps asking where the
// device is, so the bar and `lockiducky status` stay honest while it holds.
package inhibit

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"

	"lockiducky/internal/config"
)

// probeTimeout bounds every external command an inhibit check runs. A check is
// on the daemon's tick path, so a wedged helper must not be able to stall the
// watcher: a probe that overruns is treated as "no reason to hold off", which
// keeps a broken detector from disabling locking indefinitely.
const probeTimeout = 2 * time.Second

// Inhibitor evaluates the configured reasons not to lock, in order.
type Inhibitor struct {
	checks []check
}

type check struct {
	// reason is written into the published state and the logs, so it reads as
	// the end of the sentence "not locking: ...".
	reason string
	held   func() bool
}

// New builds the inhibitor from config. Like the locker, an explicit command is
// taken at face value; the built-in remote-session check is autodetected and
// contributes nothing on a machine with no remote-desktop server installed.
func New(cfg config.Inhibit) *Inhibitor {
	var i Inhibitor

	if cfg.RemoteSession && onPath("wayvncctl") {
		i.checks = append(i.checks, check{
			reason: "a VNC client is connected",
			held:   wayvncClientAttached,
		})
	}

	if cmd := strings.TrimSpace(cfg.Command); cmd != "" {
		i.checks = append(i.checks, check{
			reason: "inhibit.command reported a reason to wait",
			held:   func() bool { return shellSucceeds(cmd) },
		})
	}

	return &i
}

// Reason returns why an automatic lock is being held off, or "" when nothing is
// holding it off.
func (i *Inhibitor) Reason() string {
	for _, c := range i.checks {
		if c.held() {
			return c.reason
		}
	}
	return ""
}

// Reasons names the checks in play, for the daemon's startup log. An empty
// slice means nothing will ever inhibit a lock, which is worth being able to
// see in the journal rather than having to infer.
func (i *Inhibitor) Reasons() []string {
	names := make([]string, 0, len(i.checks))
	for _, c := range i.checks {
		names = append(names, c.reason)
	}
	return names
}

// wayvncClientAttached reports whether wayvnc currently has a client.
//
// `wayvncctl -j client-list` prints a JSON array, so an empty array is the
// no-clients answer. A wayvnc that is down, restarting or unreachable is not an
// error worth surfacing: nobody is watching remotely, which is exactly the case
// where locking is fine. That matches how the machine's own wfh-privacy-auto.sh
// reads client presence.
func wayvncClientAttached() bool {
	out, err := probe("wayvncctl", "-j", "client-list")
	if err != nil {
		return false
	}
	var clients []json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(out), &clients); err != nil {
		return false
	}
	return len(clients) > 0
}

// shellSucceeds runs an operator-supplied command and reports whether it exited
// 0. Exit 0 means "hold off"; anything else, including a command that could not
// be run at all, means locking may proceed.
func shellSucceeds(command string) bool {
	_, err := probe("sh", "-c", command)
	return err == nil
}

func probe(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output() //nolint:gosec // operator-supplied command
}

func onPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
