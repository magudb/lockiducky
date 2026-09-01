package cmd

import (
	"encoding/json"
	"fmt"
	"time"

	"lockiducky/internal/bar"
	"lockiducky/internal/state"

	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show what the daemon currently sees",
	Long: `Print the daemon's live view: whether the device is present, how long the
last ping took, and whether a lock is pending.

This reads the state the daemon publishes, so it needs no Bluetooth access and
never pings the device itself.`,
	RunE: showStatus,
}

func init() {
	rootCmd.AddCommand(statusCmd)
	statusCmd.Flags().Bool("json", false, "print the raw published state as JSON")
	statusCmd.Flags().Bool("bar", false, "print one line of status-bar JSON")
}

func showStatus(cmd *cobra.Command, _ []string) error {
	asJSON, _ := cmd.Flags().GetBool("json")
	asBar, _ := cmd.Flags().GetBool("bar")

	s, err := state.Read()

	// The bar polls this on a timer and shows nothing at all when the command
	// fails, so every failure has to come out as a state to render. An
	// unreadable state file means the same thing to a viewer as a stopped
	// daemon: nothing is watching.
	if asBar {
		if err != nil {
			s = nil
		}
		line, err := bar.JSON(s)
		if err != nil {
			return err
		}
		fmt.Println(line)
		return nil
	}

	if err != nil {
		return err
	}

	if asJSON {
		if s == nil {
			fmt.Println("null")
			return nil
		}
		out, err := json.MarshalIndent(s, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(out))
		return nil
	}

	if s == nil || s.Stale() {
		fmt.Println("Daemon:   not running")
		fmt.Println("Start it: systemctl --user start lockiducky")
		return nil
	}

	device := s.DeviceName
	if device == "" {
		device = s.DeviceMAC
	}
	fmt.Printf("Device:   %s (%s)\n", device, s.DeviceMAC)

	if s.Present {
		fmt.Printf("Presence: present (%s)\n", s.Latency.D().Round(time.Millisecond))
	} else {
		fmt.Printf("Presence: away (%d missed pings)\n", s.ConsecutiveFailures)
	}
	if s.LastError != "" {
		fmt.Printf("Last ping: %s\n", s.LastError)
	}

	fmt.Printf("Screen:   %s\n", lockedWord(s.Locked))
	if s.Override {
		fmt.Println("Override: ON - automatic locking is paused")
	} else if s.InhibitedBy != "" {
		fmt.Printf("Locking:  held off - %s\n", s.InhibitedBy)
	} else if !s.LockAt.IsZero() {
		fmt.Printf("Locking:  at %s (in %s)\n",
			s.LockAt.Format("15:04:05"), time.Until(s.LockAt).Round(time.Second))
	}
	return nil
}

func lockedWord(locked bool) string {
	if locked {
		return "locked"
	}
	return "unlocked"
}
