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

	// Determine status
	if state.Config == nil || state.Config.Device.MAC == "" {
		// Not configured
		output.Text = "LockiDucky: N/A"
		output.Alt = "not_configured"
		output.Tooltip = "LockiDucky: Not configured"
		output.Class = "warning"
		output.Percentage = 0
	} else if state.Device == nil || !state.Device.Present {
		// Device not found / away
		lockIcon := "Unlocked"
		if isLocked {
			lockIcon = "Locked"
		}
		output.Text = fmt.Sprintf("%s | Away", lockIcon)
		output.Alt = "device_away"
		tooltip := "LockiDucky: Device away"
		if state.Device != nil {
			tooltip = fmt.Sprintf("LockiDucky: Device away\nDevice: %s\nFailures: %d",
				state.Device.Name, state.Device.ConsecutiveFailures)
		}
		output.Tooltip = tooltip
		output.Class = "critical"
		output.Percentage = 0
	} else {
		// Device present
		lockIcon := "Unlocked"
		if isLocked {
			lockIcon = "Locked"
		}

		latencyStr := state.Device.LastLatency.Round(time.Millisecond).String()

		if state.Config.ManualOverride {
			output.Text = fmt.Sprintf("Override | %s", lockIcon)
			output.Alt = "manual_override"
			output.Tooltip = fmt.Sprintf("LockiDucky: Manual override active\nDevice: %s\nLatency: %s",
				state.Device.Name, latencyStr)
			output.Class = "warning"
		} else {
			output.Text = fmt.Sprintf("%s | Present", lockIcon)
			output.Alt = "active"
			output.Tooltip = fmt.Sprintf("LockiDucky: Active\nDevice: %s\nLatency: %s\nLast seen: %s ago",
				state.Device.Name, latencyStr, state.Device.TimeSinceLastSeen().Round(time.Second).String())
			output.Class = "good"
		}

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
func GenerateWaybarCSS() string {
	return `
/* LockiDucky Waybar Widget Styles */
#lockiducky {
    background-color: #1e1e1e;
    color: #ffffff;
    border-radius: 8px;
    padding: 0 10px;
    margin: 5px;
    font-family: "Font Awesome 6 Free", monospace;
}

#lockiducky.good {
    background-color: #10b981;
    color: #ffffff;
}

#lockiducky.warning {
    background-color: #f59e0b;
    color: #1f2937;
}

#lockiducky.error,
#lockiducky.critical {
    background-color: #ef4444;
    color: #ffffff;
}

#lockiducky:hover {
    background-color: #374151;
}

#lockiducky.good:hover {
    background-color: #059669;
}

#lockiducky.warning:hover {
    background-color: #d97706;
}

#lockiducky.error:hover,
#lockiducky.critical:hover {
    background-color: #dc2626;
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
