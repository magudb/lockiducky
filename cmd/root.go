// Package cmd implements the lockiducky command line.
package cmd

import (
	"errors"
	"fmt"
	"os"

	"lockiducky/internal/config"

	"github.com/spf13/cobra"
)

// BuildInfo is stamped in at link time.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

var configPath string

var rootCmd = &cobra.Command{
	Use:   "lockiducky",
	Short: "Lock the screen when your phone walks away",
	Long: `LockiDucky watches a Bluetooth device with L2CAP echo requests and locks
the screen once the device stops answering. Coming back cancels a pending lock.

It is built for Omarchy 4 (Hyprland + Quickshell), and falls back to logind
elsewhere.`,
	SilenceUsage: true,
}

// Execute runs the CLI.
func Execute(info BuildInfo) {
	rootCmd.Version = fmt.Sprintf("%s (commit %s, built %s)", info.Version, info.Commit, info.Date)
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&configPath, "config", "",
		"config file (default: $XDG_CONFIG_HOME/lockiducky/config.yaml)")
}

// loadConfig reads the config, turning "no config yet" into a directly
// actionable message rather than a stack of wrapped errors.
func loadConfig() (*config.Config, error) {
	var (
		cfg *config.Config
		err error
	)
	if configPath != "" {
		cfg, err = config.LoadFile(configPath)
	} else {
		cfg, err = config.Load()
	}
	if errors.Is(err, config.ErrNotFound) {
		return nil, fmt.Errorf("%w\nrun 'lockiducky init' to write one", err)
	}
	return cfg, err
}
