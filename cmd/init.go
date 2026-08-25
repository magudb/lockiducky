package cmd

import (
	"fmt"

	"lockiducky/internal/config"

	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Write an annotated config file",
	Long: `Create $XDG_CONFIG_HOME/lockiducky/config.yaml from the built-in template if
it does not exist yet. An existing config is never overwritten - LockiDucky only
ever reads it, so your comments and formatting stay put.`,
	Args: cobra.NoArgs,
	RunE: func(_ *cobra.Command, _ []string) error {
		path, created, err := config.Init()
		if err != nil {
			return err
		}
		if !created {
			fmt.Printf("Config already exists: %s\n", path)
			return nil
		}
		fmt.Printf("Wrote %s\n\n", path)
		fmt.Println("Next: find your device with 'bluetoothctl devices', put its address")
		fmt.Println("in device.mac, then check it with 'lockiducky ping'.")
		return nil
	},
}

func init() { rootCmd.AddCommand(initCmd) }
