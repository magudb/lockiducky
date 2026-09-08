package cmd

import (
	"context"
	"log"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/inhibit"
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

	holdOffs := inhibit.New(cfg.Inhibit)

	log.Printf("watching %s every %s, locking via %s after %d missed pings + %s",
		pinger.MAC(), cfg.Ping.Interval, screen.Method(), cfg.Ping.FailureThreshold, cfg.LockDelay)
	if cfg.Ping.AwayInterval.D() > cfg.Ping.Interval.D() {
		log.Printf("backing the ping off to %s once the device is away and the screen is locked",
			cfg.Ping.AwayInterval)
	}
	if reasons := holdOffs.Reasons(); len(reasons) > 0 {
		log.Printf("a lock will be held off while: %s", strings.Join(reasons, "; "))
	}
	if dryRun {
		log.Print("dry run: the screen will not actually be locked")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	w := &watch.Watcher{
		Cfg:       cfg,
		Pinger:    pinger,
		Screen:    screen,
		Inhibitor: holdOffs,
		Verbose:   verbose,
		DryRun:    dryRun,
	}

	// The published state is deliberately left behind on exit so a restart can
	// pick up where the last run left off. Readers fall back to "not running"
	// once it goes stale, which is what makes that safe.
	if prev, err := state.Read(); err == nil && w.Resume(prev) {
		log.Print("resumed the previous run's view of the device")
	}

	// A timer rather than a ticker, because the watcher varies the wait: it
	// backs the ping off once the device is away and the screen is locked, so
	// an absent phone stops monopolising the Bluetooth adapter.
	w.Tick()
	timer := time.NewTimer(w.NextInterval())
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Print("stopped")
			return nil
		case <-timer.C:
			w.Tick()
			timer.Reset(w.NextInterval())
		}
	}
}
