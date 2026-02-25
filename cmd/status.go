package cmd

import (
	"encoding/json"
	"fmt"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/locker"
	"lockiducky/internal/waybar"

	"github.com/spf13/cobra"
)

type Status struct {
	Locked         bool   `json:"locked"`
	ManualOverride bool   `json:"manual_override"`
	DeviceFound    bool   `json:"device_found"`
	RSSI           int    `json:"rssi"`
	Distance       string `json:"distance"`
	LastSeen       string `json:"last_seen"`
	Status         string `json:"status"`
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show current LockiDucky status",
	Long: `Display the current status of LockiDucky including:
- Lock state
- Manual override status
- iPhone detection status
- Current RSSI value
- Estimated distance
- Last seen time`,
	Run: showStatus,
}

func init() {
	rootCmd.AddCommand(statusCmd)

	statusCmd.Flags().BoolP("json", "j", false, "Output status as JSON")
	statusCmd.Flags().BoolP("watch", "w", false, "Continuously watch status")
	statusCmd.Flags().Bool("waybar", false, "Output in Waybar format")
}

func showStatus(cmd *cobra.Command, args []string) {
	jsonOutput, _ := cmd.Flags().GetBool("json")
	watch, _ := cmd.Flags().GetBool("watch")
	waybarOutput, _ := cmd.Flags().GetBool("waybar")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		return
	}

	// Initialize components if device is configured
	var scanner *bluetooth.Scanner
	var systemLocker *locker.SystemLocker

	if cfg.Device.MAC != "" {
		scanner, err = bluetooth.NewScanner(cfg.Device.MAC)
		if err != nil {
			fmt.Printf("Error creating scanner: %v\n", err)
		} else {
			defer scanner.Close()
		}

		systemLocker, err = locker.NewSystemLocker()
		if err != nil {
			fmt.Printf("Error creating locker: %v\n", err)
		}
	}

	// Handle Waybar output
	if waybarOutput {
		state := &waybar.WidgetState{
			Config:      cfg,
			Scanner:     scanner,
			Locker:      systemLocker,
			IsConnected: scanner != nil,
		}

		if scanner != nil {
			state.Device = scanner.GetTargetDevice()
		}

		output, err := waybar.GenerateWaybarOutput(state)
		if err != nil {
			fmt.Printf("Error generating Waybar output: %v\n", err)
			return
		}
		fmt.Println(output)
		return
	}

	// Get actual status
	var device *bluetooth.Device
	isLocked := false
	deviceFound := false
	rssi := -100
	distance := "Unknown"
	lastSeen := "Never"

	if scanner != nil {
		device = scanner.GetTargetDevice()
		if device != nil && !device.IsStale(30) {
			deviceFound = true
			rssi = device.RSSI
			distance = device.EstimateDistance()
			lastSeen = device.TimeSinceLastSeen().String() + " ago"
		}
	}

	if systemLocker != nil {
		locked, err := systemLocker.IsLocked()
		if err == nil {
			isLocked = locked
		}
	}

	status := Status{
		Locked:         isLocked,
		ManualOverride: cfg.ManualOverride,
		DeviceFound:    deviceFound,
		RSSI:           rssi,
		Distance:       distance,
		LastSeen:       lastSeen,
		Status:         determineStatus(cfg, deviceFound, isLocked),
	}

	if jsonOutput {
		output, err := json.MarshalIndent(status, "", "  ")
		if err != nil {
			fmt.Printf("Error marshaling status: %v\n", err)
			return
		}
		fmt.Println(string(output))
	} else {
		if isLocked {
			fmt.Printf("🔒 Status: %s\n", status.Status)
		} else {
			fmt.Printf("🔓 Status: %s\n", status.Status)
		}
		fmt.Printf("📱 Device Found: %t\n", status.DeviceFound)
		if deviceFound {
			fmt.Printf("📶 RSSI: %d dBm (%s)\n", status.RSSI, status.Distance)
			fmt.Printf("🕐 Last Seen: %s\n", status.LastSeen)
		}
		if status.ManualOverride {
			fmt.Printf("✋ Manual Override: ACTIVE\n")
		}
		if cfg.Device.MAC == "" {
			fmt.Printf("⚠️  No target device configured. Run 'lockiducky config' to set up.\n")
		}
	}

	if watch {
		fmt.Println("\nWatching status (Ctrl+C to stop)...")
		// NOTE: Watch mode not implemented. Would require polling getStatus() in a loop
	}
}

func determineStatus(cfg *config.Config, deviceFound, isLocked bool) string {
	if cfg.Device.MAC == "" {
		return "Not configured"
	}
	if cfg.ManualOverride {
		return "Manual override active"
	}
	if !deviceFound {
		return "Target device not found"
	}
	if isLocked {
		return "Screen locked - device out of range"
	}
	return "Active - device in range"
}
