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
	"html"
	"strings"

	"lockiducky/internal/state"
)

// Nerd Font glyphs, from the Material Design Icons range. A bar without a Nerd
// Font shows tofu, which is why the tooltip carries the whole story too.
const (
	iconPresent = "\U000F0306" // open padlock: device nearby
	iconAway    = "\U000F033E" // closed padlock: device gone
	iconPaused  = "\U000F03E4" // pause bars: automatic locking paused
	iconUnknown = "\U000F033F" // padlock with a question mark: nothing is watching
	iconRemote  = "\U000F08B1" // remote desktop: a lock is being held off for now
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
	case s.InhibitedBy != "":
		// Away, but something says locking now would be wrong - a remote session,
		// most often. Worth the accent: the screen is deliberately staying open.
		return Output{
			Text:    iconRemote,
			Tooltip: tooltip("LockiDucky: not locking — "+s.InhibitedBy, device, s),
			Class:   []string{"inhibited", "active"},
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

// tooltip escapes the device name because both bars render tooltips as Pango
// markup, where a name containing & or < would swallow the rest of the text.
func tooltip(headline, device string, s *state.State) string {
	lines := []string{headline, "Device: " + html.EscapeString(device)}
	if s.Present {
		lines = append(lines, "Latency: "+s.Latency.String())
	} else {
		lines = append(lines, fmt.Sprintf("Missed pings: %d", s.ConsecutiveFailures))
	}
	if !s.LockAt.IsZero() && !s.Override && s.InhibitedBy == "" {
		lines = append(lines, "Locking at "+s.LockAt.Format("15:04:05"))
	}
	if s.Locked {
		lines = append(lines, "Screen is locked")
	}
	return strings.Join(lines, "\n")
}
