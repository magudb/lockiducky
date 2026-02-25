package waybar

import (
	"encoding/json"
	"fmt"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/locker"
)

type WaybarOutput struct {
	Text       string            `json:"text"`
	Alt        string            `json:"alt"`
	Tooltip    string            `json:"tooltip"`
	Class      string            `json:"class"`
	Percentage int               `json:"percentage"`
	Custom     map[string]string `json:"custom,omitempty"`
}

type WidgetState struct {
	Config *config.Config
	Locker *locker.SystemLocker
	Device *bluetooth.Device
}

func GenerateWaybarOutput(state *WidgetState) (string, error) {
	output := &WaybarOutput{
		Custom: make(map[string]string),
	}

	// Get current lock status
	isLocked := false
	if state.Locker != nil {
		locked, err := state.Locker.IsLocked()
		if err == nil {
			isLocked = locked
		}
	}

	// Nerd Font icons
	// 󰌆 = lock-open-variant, 󰌾 = lock, 󰏤 = pause, 󰌿 = lock-question
	const (
		iconPresent  = "󰌆" // lock open - device nearby, unlocked
		iconAway     = "󰌾" // lock - device gone
		iconPaused   = "󰏤" // pause - override active
		iconUnknown  = "󰌿" // lock question - not configured
	)

	// Determine status
	if state.Config == nil || state.Config.Device.MAC == "" {
		output.Text = iconUnknown
		output.Alt = "not_configured"
		output.Tooltip = "LockiDucky: Not configured\nRun 'lockiducky config' to set up"
		output.Class = "unconfigured"
		output.Percentage = 0
	} else if state.Config.ManualOverride {
		output.Text = iconPaused
		output.Alt = "paused"
		tooltip := "LockiDucky: Paused (click to resume)"
		if state.Device != nil && state.Device.Present {
			latencyStr := state.Device.LastLatency.Round(time.Millisecond).String()
			tooltip = fmt.Sprintf("LockiDucky: Paused (click to resume)\nDevice: %s\nLatency: %s",
				state.Device.Name, latencyStr)
		}
		output.Tooltip = tooltip
		output.Class = "paused"
		output.Percentage = 50
	} else if state.Device == nil || !state.Device.Present {
		output.Text = iconAway
		output.Alt = "away"
		tooltip := "LockiDucky: Device away"
		if state.Device != nil {
			tooltip = fmt.Sprintf("LockiDucky: Device away\nDevice: %s\nPing failures: %d",
				state.Device.Name, state.Device.ConsecutiveFailures)
		}
		output.Tooltip = tooltip
		output.Class = "away"
		output.Percentage = 0
	} else {
		latencyStr := state.Device.LastLatency.Round(time.Millisecond).String()
		output.Text = iconPresent
		output.Alt = "present"
		output.Tooltip = fmt.Sprintf("LockiDucky: Device nearby (click to pause)\nDevice: %s\nLatency: %s",
			state.Device.Name, latencyStr)
		output.Class = "present"
		output.Percentage = 100
	}

	// Add custom fields
	if state.Device != nil {
		output.Custom["device_name"] = state.Device.Name
		output.Custom["present"] = fmt.Sprintf("%t", state.Device.Present)
		if state.Device.Present {
			output.Custom["latency"] = state.Device.LastLatency.Round(time.Millisecond).String()
		}
	}
	if isLocked {
		output.Custom["locked"] = "true"
	} else {
		output.Custom["locked"] = "false"
	}

	jsonOutput, err := json.Marshal(output)
	if err != nil {
		return "", fmt.Errorf("failed to marshal waybar output: %w", err)
	}

	return string(jsonOutput), nil
}

// GenerateWaybarCSS returns CSS for Waybar styling.
// Classes match GenerateWaybarOutput: present, away, paused, unconfigured.
func GenerateWaybarCSS() string {
	return `
/* LockiDucky Waybar Widget Styles */
#custom-lockiducky {
    padding: 0 8px;
}

#custom-lockiducky.present {
    color: #8bc34a; /* green - device nearby */
}

#custom-lockiducky.away {
    color: #e06c75; /* red - device gone */
}

#custom-lockiducky.paused {
    color: #e5c07b; /* yellow - override active */
}

#custom-lockiducky.unconfigured {
    color: #6a7a71; /* gray - not set up */
}
`
}

// GenerateWaybarConfig returns a Waybar configuration snippet.
func GenerateWaybarConfig() string {
	return `
{
    "lockiducky": {
        "format": "{}",
        "return-type": "json",
        "exec": "lockiducky status --json --waybar",
        "interval": 2,
        "on-click": "lockiducky override",
        "on-click-right": "lockiducky config",
        "tooltip": true
    }
}
`
}
