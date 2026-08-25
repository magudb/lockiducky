// Package bar renders the status-bar widget payload.
//
// The JSON shape is Waybar's, which is what Omarchy 4's Quickshell bar parses
// for a `command` module. Quickshell honours only text, tooltip and class, and
// treats class as meaningful only when it is (or contains) "active", so state
// is carried by the icon and the accent is reserved for states worth noticing.
package bar

import (
	"encoding/json"
	"fmt"
	"strings"

	"lockiducky/internal/state"
)

// Nerd Font glyphs.
const (
	iconPresent = "\U000F0306" // lock-open-variant: device nearby
	iconAway    = "\U000F033E" // lock: device gone, lock pending or done
	iconPaused  = "\U000F03E4" // pause: automatic locking paused
	iconUnknown = "\U000F033F" // lock-question: not configured or daemon down
)

// Output is one bar payload.
type Output struct {
	Text    string   `json:"text"`
	Tooltip string   `json:"tooltip"`
	Class   []string `json:"class"`
}

// Render turns the daemon's published state into a bar payload. A nil or stale
// state means the daemon is not running.
func Render(s *state.State) Output {
	if s == nil || s.Stale() {
		return Output{
			Text:    iconUnknown,
			Tooltip: "LockiDucky: daemon not running\nsystemctl --user start lockiducky",
			Class:   []string{"stopped", "active"},
		}
	}

	device := s.DeviceName
	if device == "" {
		device = s.DeviceMAC
	}

	switch {
	case s.Override:
		return Output{
			Text:    iconPaused,
			Tooltip: tooltip("LockiDucky: paused — click to resume", device, s),
			Class:   []string{"paused", "active"},
		}
	case s.Present:
		return Output{
			Text:    iconPresent,
			Tooltip: tooltip("LockiDucky: device nearby — click to pause", device, s),
			Class:   []string{"present"},
		}
	case !s.Seen:
		// Never answered since the daemon started: almost always a wrong address
		// or a binary without CAP_NET_RAW, and nothing will lock until it does.
		headline := "LockiDucky: no contact with the device yet"
		if s.LastError != "" {
			headline += "\n" + s.LastError
		}
		return Output{
			Text:    iconUnknown,
			Tooltip: tooltip(headline, device, s),
			Class:   []string{"unseen", "active"},
		}
	default:
		return Output{
			Text:    iconAway,
			Tooltip: tooltip("LockiDucky: device away", device, s),
			Class:   []string{"away"},
		}
	}
}

// JSON renders the payload as the single line the bar expects.
func JSON(s *state.State) (string, error) {
	out, err := json.Marshal(Render(s))
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func tooltip(headline, device string, s *state.State) string {
	lines := []string{headline, "Device: " + device}
	if s.Present {
		lines = append(lines, "Latency: "+s.Latency.String())
	} else {
		lines = append(lines, fmt.Sprintf("Missed pings: %d", s.ConsecutiveFailures))
	}
	if !s.LockAt.IsZero() && !s.Override {
		lines = append(lines, "Locking at "+s.LockAt.Format("15:04:05"))
	}
	if s.Locked {
		lines = append(lines, "Screen is locked")
	}
	return strings.Join(lines, "\n")
}
