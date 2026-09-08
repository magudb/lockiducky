// Package watch holds the decision the whole tool exists to make: given a run
// of answered and unanswered pings, when should the screen lock?
//
// It is separated from the daemon command so that decision can be driven a tick
// at a time in a test, without a Bluetooth adapter or a screen.
package watch

import (
	"log"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/state"
)

// Pinger asks the device whether it is still there.
type Pinger interface {
	Ping() bluetooth.Result
}

// Screen is the part of the locker the watcher needs.
type Screen interface {
	Lock() error
	IsLocked() (bool, error)
}

// Inhibitor reports a reason an automatic lock should be held off right now, or
// "" when there is none. See internal/inhibit.
type Inhibitor interface {
	Reason() string
}

// Watcher decides when to lock, and publishes what it saw. Everything it
// remembers between ticks lives here; Tick is only ever called from one
// goroutine, so none of it needs guarding.
type Watcher struct {
	Cfg    *config.Config
	Pinger Pinger
	Screen Screen
	// Inhibitor is optional: nil means nothing ever holds off a lock.
	Inhibitor Inhibitor
	Verbose   bool
	DryRun    bool

	failures int
	lockAt   time.Time
	// seen records whether the device has answered at all this run.
	seen bool
	// armed is what makes a lock allowed. It starts false so a daemon launched
	// while the phone is elsewhere does not lock the screen out from under a
	// login, and clears again once a lock succeeds so an absent device is locked
	// for once rather than once per tick - and so a screen the user has just
	// unlocked by hand is left alone until the phone is actually back.
	armed bool
	// lastInhibit is the reason reported on the previous tick, so a remote
	// session that lasts all afternoon logs one line when it starts and one
	// when it ends rather than one per interval.
	lastInhibit string
	// interval is how long to wait before the next ping. It grows while the
	// device is away and the screen is already locked; see NextInterval. Zero
	// means it has not been computed yet and the configured interval applies.
	interval time.Duration
}

// NextInterval is how long the caller should wait before calling Tick again.
//
// It is the configured interval whenever the answer could still change
// something, and backs off towards ping.away_interval once the device is away
// and the screen is already locked - at which point a faster poll decides
// nothing and only keeps the adapter paging a device that is not there.
func (w *Watcher) NextInterval() time.Duration {
	if w.interval <= 0 {
		return w.Cfg.Ping.Interval.D()
	}
	return w.interval
}

// Resume carries a previous daemon's view across a restart. Without it, a
// `systemctl restart` or a crash-restart while the device is out of range
// leaves the watcher disarmed and silently unable to lock until the device
// comes back - the exact situation you most want it working in.
//
// It deliberately only spans a restart, not an arbitrary gap: the published
// state lives in $XDG_RUNTIME_DIR, which the session takes with it on logout,
// and anything older than a handful of intervals is treated as a cold start so
// that a daemon started by hand hours later still refuses to lock a session the
// user is plainly sitting at.
func (w *Watcher) Resume(prev *state.State) bool {
	if prev == nil || prev.DeviceMAC != w.Cfg.Device.MAC {
		return false
	}
	if time.Since(prev.UpdatedAt) > 10*w.Cfg.Ping.Interval.D() {
		return false
	}

	w.seen = prev.Seen
	// A screen that is already locked needs no second lock; the next answered
	// ping re-arms anyway.
	w.armed = prev.Seen && !prev.Locked
	w.failures = prev.ConsecutiveFailures
	w.lockAt = prev.LockAt
	return true
}

// Tick sends one ping and acts on the answer.
func (w *Watcher) Tick() {
	// The ping happens even while override is on, so the bar keeps telling the
	// truth about where the phone is. Override suppresses locking, not looking.
	res := w.Pinger.Ping()
	if res.Success {
		w.failures = 0
		w.armed = true
		w.seen = true
	} else {
		w.failures++
	}

	override := state.Override()

	// An explicit override already suppresses locking, so there is no point
	// paying for an inhibit probe - which shells out - while one is in force.
	inhibitedBy := ""
	if !override && w.Inhibitor != nil {
		inhibitedBy = w.Inhibitor.Reason()
	}
	w.logInhibitChange(inhibitedBy)

	switch {
	case override:
		w.cancelPendingLock("override is on")
	case inhibitedBy != "":
		w.cancelPendingLock(inhibitedBy)
	case res.Success:
		w.cancelPendingLock("device is back")
	default:
		w.handleAway()
	}

	switch {
	case res.Success && w.Verbose:
		log.Printf("present (%s)", res.Latency.Round(time.Millisecond))
	case !res.Success && (w.Verbose || w.failures == 1):
		log.Printf("missed ping %d/%d: %v", w.failures, w.Cfg.Ping.FailureThreshold, res.Err)
	}

	locked := w.readLocked()
	w.updateInterval(res.Success, locked)
	w.publish(res, override, inhibitedBy, locked)
}

// updateInterval backs the ping off, or restores it to the configured rate.
//
// The backoff deliberately does not apply while a lock is pending or while the
// screen is unlocked: those are the moments the next answer decides whether to
// lock, so they keep the full rate and lock timing is unchanged.
func (w *Watcher) updateInterval(present, locked bool) {
	base := w.Cfg.Ping.Interval.D()
	max := w.Cfg.Ping.AwayInterval.D()
	if w.interval <= 0 {
		w.interval = base
	}
	if present || !locked || max <= base || !w.lockAt.IsZero() {
		w.interval = base
		return
	}
	w.interval *= 2
	if w.interval > max {
		w.interval = max
	}
}

func (w *Watcher) readLocked() bool {
	locked, err := w.Screen.IsLocked()
	if err != nil {
		if w.Verbose {
			log.Printf("could not read lock state: %v", err)
		}
		return false
	}
	return locked
}

func (w *Watcher) handleAway() {
	if w.failures < w.Cfg.Ping.FailureThreshold || !w.armed {
		return
	}
	if w.lockAt.IsZero() {
		w.lockAt = time.Now().Add(w.Cfg.LockDelay.D())
		log.Printf("device away after %d missed pings, locking in %s", w.failures, w.Cfg.LockDelay)
		return
	}
	if time.Now().Before(w.lockAt) {
		return
	}

	// Clearing the deadline before the attempt means a failure re-arms the
	// grace period rather than retrying every tick.
	w.lockAt = time.Time{}

	if w.DryRun {
		w.armed = false
		log.Print("dry run: would lock the screen now")
		return
	}
	if err := w.Screen.Lock(); err != nil {
		// Stay armed: a locker that failed once should get another go, not be
		// quietly given up on until the device comes back.
		log.Printf("could not lock the screen: %v", err)
		return
	}
	w.armed = false
	log.Print("screen locked")
}

// logInhibitChange reports only the edges of an inhibit, since the condition
// itself is steady state and the journal is read after the fact to answer "why
// did it not lock?" rather than followed live.
func (w *Watcher) logInhibitChange(reason string) {
	if reason == w.lastInhibit {
		return
	}
	switch {
	case reason != "":
		log.Printf("holding off any lock: %s", reason)
	case w.lastInhibit != "":
		log.Printf("no longer holding off a lock: %s has cleared", w.lastInhibit)
	}
	w.lastInhibit = reason
}

func (w *Watcher) cancelPendingLock(reason string) {
	if w.lockAt.IsZero() {
		return
	}
	w.lockAt = time.Time{}
	log.Printf("pending lock cancelled: %s", reason)
}

func (w *Watcher) publish(res bluetooth.Result, override bool, inhibitedBy string, locked bool) {
	s := &state.State{
		UpdatedAt: time.Now(),
		// Measured against the interval actually in force, not the configured
		// one: while the ping is backed off, readers must not mistake a
		// deliberately slow tick for a daemon that has died.
		StaleAfter:          state.Duration(3 * w.NextInterval()),
		DeviceMAC:           w.Cfg.Device.MAC,
		DeviceName:          w.Cfg.Device.Name,
		Present:             res.Success,
		Seen:                w.seen,
		Latency:             state.Duration(res.Latency),
		ConsecutiveFailures: w.failures,
		Override:            override,
		InhibitedBy:         inhibitedBy,
		LockAt:              w.lockAt,
		Locked:              locked,
	}
	if res.Err != nil {
		s.LastError = res.Err.Error()
	}

	if err := state.Publish(s); err != nil {
		log.Printf("could not publish state: %v", err)
	}
}
