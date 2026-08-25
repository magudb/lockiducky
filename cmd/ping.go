package cmd

import (
	"fmt"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/locker"

	"github.com/spf13/cobra"
)

var pingCmd = &cobra.Command{
	Use:   "ping [mac]",
	Short: "Send one L2CAP echo request and report the result",
	Long: `Ping the configured device once, or an address given on the command line.

This exercises the same path the daemon uses, so it is the quickest way to tell
whether the address is right and whether the binary has CAP_NET_RAW. It exits
non-zero if the device does not answer.`,
	Args: cobra.MaximumNArgs(1),
	RunE: runPing,
}

func init() {
	rootCmd.AddCommand(pingCmd)
	pingCmd.Flags().IntP("count", "c", 1, "number of pings to send")
}

func runPing(cmd *cobra.Command, args []string) error {
	count, _ := cmd.Flags().GetInt("count")
	if count < 1 {
		return fmt.Errorf("--count must be at least 1")
	}

	mac := ""
	timeout := 2 * time.Second
	if len(args) == 1 {
		mac = args[0]
	} else {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		mac = cfg.Device.MAC
		timeout = cfg.Ping.Timeout.D()

		if screen, err := locker.New(cfg.Lock); err == nil {
			fmt.Printf("Lock method: %s\n", screen.Method())
		} else {
			fmt.Printf("Lock method: none (%v)\n", err)
		}
	}

	pinger, err := bluetooth.NewPinger(mac)
	if err != nil {
		return err
	}
	pinger.SetTimeout(timeout)

	var succeeded int
	for i := range count {
		if i > 0 {
			time.Sleep(time.Second)
		}
		res := pinger.Ping()
		if res.Success {
			succeeded++
			fmt.Printf("%s: response in %s\n", pinger.MAC(), res.Latency.Round(time.Millisecond))
			continue
		}
		fmt.Printf("%s: %v\n", pinger.MAC(), res.Err)
	}

	if succeeded == 0 {
		return fmt.Errorf("no response from %s", pinger.MAC())
	}
	return nil
}
