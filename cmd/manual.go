package cmd

import (
	"fmt"
	"os"

	"lockiducky/internal/config"
	"lockiducky/internal/locker"

	"github.com/spf13/cobra"
)

var lockCmd = &cobra.Command{
	Use:   "lock",
	Short: "Manually lock the screen",
	Run:   manualLock,
}

var unlockCmd = &cobra.Command{
	Use:   "unlock",
	Short: "Manually unlock with override",
	Run:   manualUnlock,
}

var overrideCmd = &cobra.Command{
	Use:   "override",
	Short: "Toggle manual override mode",
	Long: `Toggle manual override on/off. When enabled, the daemon skips
automatic locking. The daemon re-reads this setting each ping cycle.`,
	Run: toggleOverride,
}

func init() {
	rootCmd.AddCommand(lockCmd)
	rootCmd.AddCommand(unlockCmd)
	rootCmd.AddCommand(overrideCmd)

	overrideCmd.Flags().Bool("on", false, "Enable override mode")
	overrideCmd.Flags().Bool("off", false, "Disable override mode")
}

func manualLock(cmd *cobra.Command, args []string) {
	systemLocker, err := locker.NewSystemLocker()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if err := systemLocker.Lock(); err != nil {
		fmt.Fprintf(os.Stderr, "Lock failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Screen locked")
}

func manualUnlock(cmd *cobra.Command, args []string) {
	systemLocker, err := locker.NewSystemLocker()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	if err := systemLocker.Unlock(); err != nil {
		fmt.Fprintf(os.Stderr, "Unlock failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Screen unlocked")
}

func toggleOverride(cmd *cobra.Command, args []string) {
	on, _ := cmd.Flags().GetBool("on")
	off, _ := cmd.Flags().GetBool("off")

	if on && off {
		fmt.Fprintln(os.Stderr, "Cannot specify both --on and --off")
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	if on {
		cfg.ManualOverride = true
	} else if off {
		cfg.ManualOverride = false
	} else {
		cfg.ManualOverride = !cfg.ManualOverride
	}

	if err := cfg.Save(); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
		os.Exit(1)
	}

	if cfg.ManualOverride {
		fmt.Println("Manual override ENABLED - automatic locking paused")
	} else {
		fmt.Println("Manual override DISABLED - automatic locking resumed")
	}
}
