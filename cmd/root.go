package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "lockiducky",
	Short: "RSSI-based computer lock/unlock tool",
	Long: `LockiDucky automatically locks and unlocks your computer based on the
proximity of your iPhone using Bluetooth RSSI (Received Signal Strength Indicator).

The tool monitors your iPhone's Bluetooth signal strength and locks your computer
when you move away, unlocking it when you return. Manual override is always available
for situations when you forget your phone.`,
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.lockiducky.yaml)")
	rootCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		// Try the standard config location first
		configDir := filepath.Join(home, ".config", "lockiducky")
		viper.AddConfigPath(configDir)

		// Fallback paths
		viper.AddConfigPath(home)
		viper.AddConfigPath(".")
		viper.AddConfigPath("./configs")

		viper.SetConfigType("yaml")
		viper.SetConfigName("config")
	}

	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		// Create default config if none exists
		home, _ := os.UserHomeDir()
		configDir := filepath.Join(home, ".config", "lockiducky")
		configPath := filepath.Join(configDir, "config.yaml")

		if _, err := os.Stat(configPath); os.IsNotExist(err) {
			// Config directory exists but no config file, this is normal for first run
		}
	} else {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	}
}
