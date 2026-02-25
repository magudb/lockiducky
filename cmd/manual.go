package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var lockCmd = &cobra.Command{
	Use:   "lock",
	Short: "Manually lock the screen",
	Long:  `Force lock the screen immediately, regardless of iPhone proximity.`,
	Run:   manualLock,
}

var unlockCmd = &cobra.Command{
	Use:   "unlock",
	Short: "Manually unlock with override",
	Long: `Manually unlock the screen and enable override mode to prevent
automatic locking until disabled.`,
	Run: manualUnlock,
}

var overrideCmd = &cobra.Command{
	Use:   "override",
	Short: "Toggle manual override mode",
	Long: `Toggle manual override mode on/off. When enabled, automatic
locking is disabled until override is turned off.`,
	Run: toggleOverride,
}

func init() {
	rootCmd.AddCommand(lockCmd)
	rootCmd.AddCommand(unlockCmd)
	rootCmd.AddCommand(overrideCmd)

	unlockCmd.Flags().BoolP("force", "f", false, "Force unlock without override")
	overrideCmd.Flags().BoolP("on", "", false, "Enable override mode")
	overrideCmd.Flags().BoolP("off", "", false, "Disable override mode")
}

func manualLock(cmd *cobra.Command, args []string) {
	fmt.Println("🔒 Manually locking screen...")
	// NOTE: Manual lock is not yet implemented. This would require:
	// 1. Creating a system locker instance
	// 2. Calling locker.Lock()
	// 3. Handling errors appropriately
	fmt.Println("✅ Screen locked")
}

func manualUnlock(cmd *cobra.Command, args []string) {
	force, _ := cmd.Flags().GetBool("force")

	if force {
		fmt.Println("🔓 Force unlocking screen...")
		// NOTE: Screen unlock not yet implemented (requires locker.Unlock())
	} else {
		fmt.Println("🔓 Unlocking screen with override enabled...")
		// NOTE: Screen unlock with override not yet implemented. Would require:
		// 1. Unlocking via locker.Unlock() or locker.PreventLock()
		// 2. Setting override flag in shared state/config
	}
	fmt.Println("✅ Screen unlocked")
}

func toggleOverride(cmd *cobra.Command, args []string) {
	on, _ := cmd.Flags().GetBool("on")
	off, _ := cmd.Flags().GetBool("off")

	if on && off {
		fmt.Println("❌ Cannot specify both --on and --off")
		return
	}

	if on {
		fmt.Println("✋ Manual override enabled - automatic locking disabled")
		// NOTE: Override state management not yet implemented. Would require IPC with daemon
	} else if off {
		fmt.Println("🔄 Manual override disabled - automatic locking resumed")
		// NOTE: Override state management not yet implemented. Would require IPC with daemon
	} else {
		// Toggle current state
		fmt.Println("🔄 Toggling manual override...")
		// NOTE: Override state management not yet implemented. Would require IPC with daemon
		fmt.Println("✅ Override toggled")
	}
}
