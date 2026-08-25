package cmd

import (
	"fmt"

	"lockiducky/internal/locker"
	"lockiducky/internal/state"

	"github.com/spf13/cobra"
)

var lockCmd = &cobra.Command{
	Use:   "lock",
	Short: "Lock the screen now",
	RunE: func(_ *cobra.Command, _ []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		screen, err := locker.New(cfg.Lock)
		if err != nil {
			return err
		}
		return screen.Lock()
	},
}

var overrideCmd = &cobra.Command{
	Use:   "override",
	Short: "Pause or resume automatic locking",
	Long: `Toggle automatic locking off and on. With it off the daemon keeps watching
and reporting, but never locks - useful when you have left your phone behind.

The setting outlives a reboot and the daemon picks it up on its next tick, so
this is safe to bind to a bar click.`,
	Args: cobra.NoArgs,
	RunE: toggleOverride,
}

func init() {
	rootCmd.AddCommand(lockCmd)
	rootCmd.AddCommand(overrideCmd)
	overrideCmd.Flags().Bool("on", false, "pause automatic locking")
	overrideCmd.Flags().Bool("off", false, "resume automatic locking")
	overrideCmd.MarkFlagsMutuallyExclusive("on", "off")
}

func toggleOverride(cmd *cobra.Command, _ []string) error {
	on, _ := cmd.Flags().GetBool("on")
	off, _ := cmd.Flags().GetBool("off")

	want := !state.Override()
	if on {
		want = true
	} else if off {
		want = false
	}

	if err := state.SetOverride(want); err != nil {
		return err
	}

	// The daemon would republish this on its next tick, but that is a ping
	// interval away and this is usually a bar click waiting for feedback. Patch
	// the published state so the next poll shows it; the daemon writes the same
	// value shortly after. Best effort - the flag file is what actually counts.
	if s, err := state.Read(); err == nil && s != nil {
		s.Override = want
		_ = state.Publish(s)
	}

	if want {
		fmt.Println("Automatic locking paused")
	} else {
		fmt.Println("Automatic locking resumed")
	}
	return nil
}
