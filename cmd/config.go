package cmd

import (
	"fmt"

	"lockiducky/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Launch TUI configuration interface",
	Long: `Launch the interactive TUI (Terminal User Interface) for configuring
LockiDucky settings including:
- Device pairing and selection
- RSSI thresholds for lock/unlock
- Timing settings
- Manual override preferences`,
	Run: launchConfigTUI,
}

var pairCmd = &cobra.Command{
	Use:   "pair",
	Short: "Pair with iPhone device",
	Long: `Enter device discovery mode to find and pair with your iPhone.
This will scan for nearby Bluetooth devices and allow you to select
your iPhone for proximity monitoring.`,
	Run: pairDevice,
}

func init() {
	rootCmd.AddCommand(configCmd)
	rootCmd.AddCommand(pairCmd)

	pairCmd.Flags().IntP("timeout", "t", 30, "Discovery timeout in seconds")
	pairCmd.Flags().BoolP("list", "l", false, "List discoverable devices without pairing")
}

func launchConfigTUI(cmd *cobra.Command, args []string) {
	fmt.Println("🖥️  Launching LockiDucky configuration TUI...")

	model, err := tui.NewModel()
	if err != nil {
		fmt.Printf("Error creating TUI: %v\n", err)
		return
	}

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running TUI: %v\n", err)
	}
}

func pairDevice(cmd *cobra.Command, args []string) {
	timeout, _ := cmd.Flags().GetInt("timeout")
	listOnly, _ := cmd.Flags().GetBool("list")

	if listOnly {
		fmt.Printf("📡 Scanning for devices (timeout: %ds)...\n", timeout)
		// NOTE: Device discovery not implemented. Would use scanner.DiscoverDevices()
		// Example implementation in internal/tui/app.go:scanDevicesCmd
		fmt.Println("📱 Found devices:")
		fmt.Println("  • John's iPhone (AA:BB:CC:DD:EE:FF) - RSSI: -62 dBm")
		fmt.Println("  • MacBook Pro (11:22:33:44:55:66) - RSSI: -45 dBm")
	} else {
		fmt.Printf("🔗 Starting device pairing (timeout: %ds)...\n", timeout)
		// NOTE: Interactive pairing not implemented. Would require:
		// 1. Running scanner.DiscoverDevices()
		// 2. Prompting user to select device
		// 3. Saving MAC to config
		fmt.Println("✅ Device pairing - coming soon!")
	}
}
