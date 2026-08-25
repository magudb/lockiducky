package cmd

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/locker"
	"lockiducky/internal/state"

	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Watch the device and lock the screen when it leaves",
	Long: `Ping the configured device on an interval and lock the screen once it has
missed enough pings in a row and the grace period has elapsed.

The daemon is the only process that opens an L2CAP socket. It publishes what it
sees so 'lockiducky status' and the bar widget can read it without pinging again.`,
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

	w := &watcher{cfg: cfg, pinger: pinger, screen: screen, verbose: verbose, dryRun: dryRun}
	defer func() {
		if err := state.Clear(); err != nil {
			log.Printf("could not clear published state: %v", err)
		}
	}()

	ticker := time.NewTicker(cfg.Ping.Interval.D())
	defer ticker.Stop()

	w.tick()
	for {
		select {
		case <-ctx.Done():
			log.Print("stopped")
			return nil
		case <-ticker.C:
			w.tick()
		}
	}
}

// watcher holds everything that survives one tick.
//
// A pending lock is a deadline rather than a timer goroutine, so there is no
// callback racing the loop for the same fields and cancelling is just clearing
// a timestamp.
type watcher struct {
	cfg     *config.Config
	pinger  *bluetooth.Pinger
	screen  *locker.Locker
	verbose bool
	dryRun  bool

	failures int
	lockAt   time.Time
	// seen records whether the device has ever answered this run.
	seen bool
	// armed gates locking on having seen the device at least once. It starts
	// false so a daemon launched while the phone is elsewhere does not lock the
	// screen out from under a login, and goes false again once a lock fires so
	// an absent device is locked for once rather than once per tick.
	armed bool
}

func (w *watcher) tick() {
	// The ping happens even while override is on, so the bar keeps telling the
	// truth about where the phone is. Override suppresses locking, not looking.
	res := w.pinger.Ping()
	if res.Success {
		w.failures = 0
		w.armed = true
		w.seen = true
	} else {
		w.failures++
	}

	override := state.Override()
	switch {
	case override:
		w.cancelPendingLock("override is on")
	case res.Success:
		w.cancelPendingLock("device is back")
	default:
		w.handleAway()
	}

	switch {
	case res.Success && w.verbose:
		log.Printf("present (%s)", res.Latency.Round(time.Millisecond))
	case !res.Success && (w.verbose || w.failures == 1):
		log.Printf("missed ping %d/%d: %v", w.failures, w.cfg.Ping.FailureThreshold, res.Err)
	}

	w.publish(res, override)
}

func (w *watcher) handleAway() {
	if w.failures < w.cfg.Ping.FailureThreshold || !w.armed {
		return
	}
	if w.lockAt.IsZero() {
		w.lockAt = time.Now().Add(w.cfg.LockDelay.D())
		log.Printf("device away after %d missed pings, locking in %s", w.failures, w.cfg.LockDelay)
		return
	}
	if time.Now().Before(w.lockAt) {
		return
	}

	w.lockAt = time.Time{}
	w.armed = false
	if w.dryRun {
		log.Print("dry run: would lock the screen now")
		return
	}
	if err := w.screen.Lock(); err != nil {
		log.Printf("could not lock the screen: %v", err)
		return
	}
	log.Print("screen locked")
}

func (w *watcher) cancelPendingLock(reason string) {
	if w.lockAt.IsZero() {
		return
	}
	w.lockAt = time.Time{}
	log.Printf("pending lock cancelled: %s", reason)
}

func (w *watcher) publish(res bluetooth.Result, override bool) {
	s := &state.State{
		UpdatedAt:           time.Now(),
		StaleAfter:          state.Duration(3 * w.cfg.Ping.Interval.D()),
		DeviceMAC:           w.cfg.Device.MAC,
		DeviceName:          w.cfg.Device.Name,
		Present:             res.Success,
		Seen:                w.seen,
		Latency:             state.Duration(res.Latency),
		ConsecutiveFailures: w.failures,
		Override:            override,
		LockAt:              w.lockAt,
	}
	if res.Err != nil {
		s.LastError = res.Err.Error()
	}
	if locked, err := w.screen.IsLocked(); err == nil {
		s.Locked = locked
	} else if w.verbose {
		log.Printf("could not read lock state: %v", err)
	}

	if err := state.Publish(s); err != nil {
		log.Printf("could not publish state: %v", err)
	}
}
