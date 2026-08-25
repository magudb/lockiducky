package cmd

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/locker"
	"lockiducky/internal/state"
	"lockiducky/internal/watch"

	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Watch the device and lock the screen when it leaves",
	Long: `Ping the configured device on an interval and lock the screen once it has
missed enough pings in a row and the grace period has elapsed.

The daemon is the only process that opens an L2CAP socket. It publishes what it
sees so 'lockiducky status' and the bar widget can read it without pinging again.`,
	Args: cobra.NoArgs,
	RunE: runDaemon,
}

func init() {
	rootCmd.AddCommand(daemonCmd)
	daemonCmd.Flags().BoolP("verbose", "v", false, "log every ping")
	daemonCmd.Flags().Bool("dry-run", false, "report what would happen, but never lock")
}

func runDaemon(cmd *cobra.Command, _ []string) error {
	verbose, _ := cmd.Flags().GetBool("verbose")
	dryRun, _ := cmd.Flags().GetBool("dry-run")

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	pinger, err := bluetooth.NewPinger(cfg.Device.MAC)
	if err != nil {
		return err
	}
	pinger.SetTimeout(cfg.Ping.Timeout.D())

	screen, err := locker.New(cfg.Lock)
	if err != nil {
		return err
	}

	log.Printf("watching %s every %s, locking via %s after %d missed pings + %s",
		pinger.MAC(), cfg.Ping.Interval, screen.Method(), cfg.Ping.FailureThreshold, cfg.LockDelay)
	if dryRun {
		log.Print("dry run: the screen will not actually be locked")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Clearing on the way out is what makes the bar say "not running" rather
	// than showing the last thing this daemon happened to see.
	defer func() {
		if err := state.Clear(); err != nil {
			log.Printf("could not clear published state: %v", err)
		}
	}()

	w := &watch.Watcher{
		Cfg:     cfg,
		Pinger:  pinger,
		Screen:  screen,
		Verbose: verbose,
		DryRun:  dryRun,
	}

	ticker := time.NewTicker(cfg.Ping.Interval.D())
	defer ticker.Stop()

	w.Tick()
	for {
		select {
		case <-ctx.Done():
			log.Print("stopped")
			return nil
		case <-ticker.C:
			w.Tick()
		}
	}
}
