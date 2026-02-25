package waybar

import (
	"encoding/json"
	"fmt"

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
	Config      *config.Config
	Scanner     *bluetooth.Scanner
	Locker      *locker.SystemLocker
	IsConnected bool
	Device      *bluetooth.Device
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

	// Get device status
	var device *bluetooth.Device
	if state.Scanner != nil {
		device = state.Scanner.GetTargetDevice()
	}

	// Determine status
	if state.Config == nil || state.Config.Device.MAC == "" {
		// Not configured
		output.Text = "🔧"
		output.Alt = "not_configured"
		output.Tooltip = "LockiDucky: Not configured"
		output.Class = "warning"
		output.Percentage = 0
	} else if device == nil || device.IsStale(30) {
		// Device not found
		output.Text = "📱❌"
		output.Alt = "device_not_found"
		output.Tooltip = "LockiDucky: Device not found"
		output.Class = "error"
		output.Percentage = 0
	} else {
		// Device found, show status
		rssiIcon := getRSSIIcon(device.RSSI)
		lockIcon := "🔓"
		if isLocked {
			lockIcon = "🔒"
		}

		if state.Config.ManualOverride {
			output.Text = fmt.Sprintf("✋%s%s", lockIcon, rssiIcon)
			output.Alt = "manual_override"
			output.Tooltip = fmt.Sprintf("LockiDucky: Manual override active\nDevice: %s\nRSSI: %d dBm (%s)",
				device.Name, device.RSSI, device.EstimateDistance())
			output.Class = "warning"
		} else {
			output.Text = fmt.Sprintf("%s%s", lockIcon, rssiIcon)
			output.Alt = "active"
			output.Tooltip = fmt.Sprintf("LockiDucky: Active\nDevice: %s\nRSSI: %d dBm (%s)\nLast seen: %s ago",
				device.Name, device.RSSI, device.EstimateDistance(), device.TimeSinceLastSeen().String())

			// Determine class based on signal strength
			if device.RSSI >= state.Config.Thresholds.UnlockRSSI {
				output.Class = "good"
			} else if device.RSSI >= state.Config.Thresholds.LockRSSI {
				output.Class = "warning"
			} else {
				output.Class = "critical"
			}
		}

		// Calculate percentage based on RSSI (for visual indicators)
		output.Percentage = calculateRSSIPercentage(device.RSSI)
	}

	// Add custom fields for advanced styling
	if device != nil {
		output.Custom["rssi"] = fmt.Sprintf("%d", device.RSSI)
		output.Custom["device_name"] = device.Name
		output.Custom["distance"] = device.EstimateDistance()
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

func getRSSIIcon(rssi int) string {
	switch {
	case rssi >= -50:
		return "📶"
	case rssi >= -60:
		return "📶"
	case rssi >= -70:
		return "📶"
	case rssi >= -80:
		return "📶"
	default:
		return "📶"
	}
}

func calculateRSSIPercentage(rssi int) int {
	// Convert RSSI to percentage (rough approximation)
	// -30 dBm = 100%, -90 dBm = 0%
	if rssi >= -30 {
		return 100
	}
	if rssi <= -90 {
		return 0
	}

	// Linear scale between -30 and -90
	return int((float64(rssi+90) / 60.0) * 100)
}

// Generate CSS for Waybar styling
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

// Generate Waybar configuration snippet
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
