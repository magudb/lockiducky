package bar

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"lockiducky/internal/state"
)

func fresh() *state.State {
	return &state.State{
		UpdatedAt:  time.Now(),
		StaleAfter: state.Duration(15 * time.Second),
		DeviceMAC:  "00:00:5E:00:53:01",
		DeviceName: "Phone",
		Present:    true,
		Seen:       true,
		Latency:    state.Duration(23 * time.Millisecond),
	}
}

func TestRender(t *testing.T) {
	stale := fresh()
	stale.UpdatedAt = time.Now().Add(-time.Hour)

	paused := fresh()
	paused.Override = true

	away := fresh()
	away.Present = false
	away.ConsecutiveFailures = 4
	away.Seen = true

	unseen := fresh()
	unseen.Present = false
	unseen.Seen = false
	unseen.LastError = "permission denied"

	tests := []struct {
		name       string
		in         *state.State
		wantIcon   string
		wantClass  string
		wantAccent bool
	}{
		{"no daemon", nil, iconUnknown, "stopped", true},
		{"stale state", stale, iconUnknown, "stopped", true},
		{"paused", paused, iconPaused, "paused", true},
		{"present", fresh(), iconPresent, "present", false},
		{"away", away, iconAway, "away", false},
		{"never seen", unseen, iconUnknown, "unseen", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Render(tt.in)
			if got.Text != tt.wantIcon {
				t.Errorf("text = %q, want %q", got.Text, tt.wantIcon)
			}
			if !slices.Contains(got.Class, tt.wantClass) {
				t.Errorf("class = %v, want it to contain %q", got.Class, tt.wantClass)
			}
			// Omarchy's Quickshell bar only reacts to the "active" class.
			if accent := slices.Contains(got.Class, "active"); accent != tt.wantAccent {
				t.Errorf("active = %v, want %v", accent, tt.wantAccent)
			}
			if got.Tooltip == "" {
				t.Error("tooltip should never be empty")
			}
		})
	}
}

func TestRenderFallsBackToMACWhenUnnamed(t *testing.T) {
	s := fresh()
	s.DeviceName = ""
	if !strings.Contains(Render(s).Tooltip, s.DeviceMAC) {
		t.Errorf("tooltip should name the device: %q", Render(s).Tooltip)
	}
}

func TestRenderShowsPendingLock(t *testing.T) {
	s := fresh()
	s.Present = false
	s.LockAt = time.Now().Add(30 * time.Second)
	if !strings.Contains(Render(s).Tooltip, "Locking at") {
		t.Errorf("a pending lock should be visible in the tooltip: %q", Render(s).Tooltip)
	}
}

// The bar consumes exactly one line of JSON per poll.
func TestJSONIsOneParsableLine(t *testing.T) {
	line, err := JSON(fresh())
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if strings.Contains(line, "\n") {
		t.Errorf("output must be a single line, got %q", line)
	}
	var decoded Output
	if err := json.Unmarshal([]byte(line), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if decoded.Text == "" {
		t.Error("decoded text is empty")
	}
}

// Both bars render tooltips as Pango markup, so a device name is not safe to
// interpolate raw.
func TestTooltipEscapesTheDeviceName(t *testing.T) {
	s := fresh()
	s.DeviceName = `Ben & Jerry's <phone>`

	got := Render(s).Tooltip
	if strings.Contains(got, "<phone>") {
		t.Errorf("angle brackets reached the tooltip unescaped: %q", got)
	}
	if !strings.Contains(got, "&amp;") {
		t.Errorf("ampersand was not escaped: %q", got)
	}
}
