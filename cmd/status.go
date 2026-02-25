package cmd

import (
	"encoding/json"
	"fmt"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/locker"
	"lockiducky/internal/waybar"

	"github.com/spf13/cobra"
)

type Status struct {
	Locked              bool   `json:"locked"`
	ManualOverride      bool   `json:"manual_override"`
	DevicePresent       bool   `json:"device_present"`
	Latency             string `json:"latency"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	Status              string `json:"status"`
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show current LockiDucky status",
	Long: `Display the current status of LockiDucky including:
- Lock state
- Manual override status
- Device presence (via L2CAP ping)
- Ping latency
- Consecutive ping failures`,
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

	// Do a single L2CAP ping to check device status
	var device *bluetooth.Device
	if cfg.Device.MAC != "" {
		pinger, err := bluetooth.NewL2Pinger(cfg.Device.MAC)
		if err != nil {
			fmt.Printf("Error creating pinger: %v\n", err)
		} else {
			pinger.SetTimeout(cfg.Ping.Timeout)
			result := pinger.Ping()
			device = &bluetooth.Device{
				MAC:  cfg.Device.MAC,
				Name: cfg.Device.Name,
			}
			if result.Success {
				device.Present = true
				device.LastSeen = time.Now()
				device.LastLatency = result.Latency
				device.ConsecutiveFailures = 0
			} else {
				device.Present = false
				device.ConsecutiveFailures = 1
			}
		}
	}

	// Initialize locker for status check
	var systemLocker *locker.SystemLocker
	systemLocker, err = locker.NewSystemLocker()
	if err != nil {
		fmt.Printf("Error creating locker: %v\n", err)
	}

	// Handle Waybar output
	if waybarOutput {
		state := &waybar.WidgetState{
			Config: cfg,
			Locker: systemLocker,
			Device: device,
		}

		output, err := waybar.GenerateWaybarOutput(state)
		if err != nil {
			fmt.Printf("Error generating Waybar output: %v\n", err)
			return
		}
		fmt.Println(output)
		return
	}

	// Get lock status
	isLocked := false
	if systemLocker != nil {
		locked, err := systemLocker.IsLocked()
		if err == nil {
			isLocked = locked
		}
	}

	// Build status
	devicePresent := device != nil && device.Present
	latencyStr := "N/A"
	consecutiveFailures := 0
	if device != nil {
		if device.Present {
			latencyStr = device.LastLatency.Round(time.Millisecond).String()
		}
		consecutiveFailures = device.ConsecutiveFailures
	}

	status := Status{
		Locked:              isLocked,
		ManualOverride:      cfg.ManualOverride,
		DevicePresent:       devicePresent,
		Latency:             latencyStr,
		ConsecutiveFailures: consecutiveFailures,
		Status:              determineStatus(cfg, devicePresent, isLocked),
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
			fmt.Printf("Lock Status: LOCKED\n")
		} else {
			fmt.Printf("Lock Status: Unlocked\n")
		}

		if device != nil {
			fmt.Printf("Device: %s (%s)\n", cfg.Device.Name, cfg.Device.MAC)
			if devicePresent {
				fmt.Printf("Presence: Present (latency: %s)\n", latencyStr)
			} else {
				fmt.Printf("Presence: Away (failures: %d)\n", consecutiveFailures)
			}
		}

		fmt.Printf("Status: %s\n", status.Status)

		if status.ManualOverride {
			fmt.Printf("Manual Override: ACTIVE\n")
		}
		if cfg.Device.MAC == "" {
			fmt.Printf("Warning: No target device configured. Run 'lockiducky config' to set up.\n")
		}
	}

	if watch {
		fmt.Println("\nWatching status (Ctrl+C to stop)...")
		// NOTE: Watch mode not implemented. Would require polling in a loop
	}
}

func determineStatus(cfg *config.Config, devicePresent, isLocked bool) string {
	if cfg.Device.MAC == "" {
		return "Not configured"
	}
	if cfg.ManualOverride {
		return "Manual override active"
	}
	if !devicePresent {
		return "Target device not found"
	}
	if isLocked {
		return "Screen locked - device present"
	}
	return "Active - device present"
}
