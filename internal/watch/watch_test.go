package watch

import (
	"errors"
	"io"
	"log"
	"testing"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/state"
)

// fakePinger answers from a script: true is a reply, false is silence. It
// repeats the last entry once the script runs out.
type fakePinger struct {
	answers []bool
	i       int
}

func (p *fakePinger) Ping() bluetooth.Result {
	answer := true
	if len(p.answers) > 0 {
		if p.i >= len(p.answers) {
			answer = p.answers[len(p.answers)-1]
		} else {
			answer = p.answers[p.i]
		}
	}
	p.i++
	if answer {
		return bluetooth.Result{Success: true, Latency: 20 * time.Millisecond}
	}
	return bluetooth.Result{Err: errors.New("no answer")}
}

type fakeScreen struct {
	locks int
	err   error
}

func (s *fakeScreen) Lock() error {
	if s.err != nil {
		return s.err
	}
	s.locks++
	return nil
}

func (s *fakeScreen) IsLocked() (bool, error) { return s.locks > 0, nil }

// newWatcher isolates the state and override files and silences the logging the
// daemon does for a human.
func newWatcher(t *testing.T, answers []bool, lockDelay time.Duration) (*Watcher, *fakeScreen) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(nil) })

	cfg := &config.Config{
		Device:    config.Device{MAC: "00:00:5E:00:53:01", Name: "Test"},
		Ping:      config.Ping{Interval: config.Duration(time.Second), Timeout: config.Duration(500 * time.Millisecond), FailureThreshold: 2},
		LockDelay: config.Duration(lockDelay),
	}
	screen := &fakeScreen{}
	return &Watcher{Cfg: cfg, Pinger: &fakePinger{answers: answers}, Screen: screen}, screen
}

func ticks(w *Watcher, n int) {
	for range n {
		w.Tick()
	}
}

// The device has to answer once before anything is allowed to lock, so a daemon
// started at login while the phone is elsewhere does not lock the session.
func TestNeverLocksBeforeTheDeviceHasEverAnswered(t *testing.T) {
	w, screen := newWatcher(t, []bool{false}, 0)
	ticks(w, 20)

	if screen.locks != 0 {
		t.Errorf("locked %d times without ever seeing the device", screen.locks)
	}
	s, _ := state.Read()
	if s == nil || s.Seen {
		t.Error("state should report the device as never seen")
	}
}

func TestLocksAfterThresholdAndDelay(t *testing.T) {
	// present, then gone for good; threshold 2, no grace period
	w, screen := newWatcher(t, []bool{true, false}, 0)

	w.Tick() // present: arms
	if screen.locks != 0 {
		t.Fatal("locked while the device was present")
	}

	w.Tick() // miss 1 of 2
	w.Tick() // miss 2 of 2: sets the deadline, does not lock yet
	if screen.locks != 0 {
		t.Fatalf("locked on the tick that set the deadline, want the next one")
	}

	w.Tick() // deadline has passed
	if screen.locks != 1 {
		t.Fatalf("locks = %d, want 1", screen.locks)
	}
}

// Once it has locked, staying away must not lock again on every tick.
func TestLocksOnlyOnceWhileTheDeviceStaysAway(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 0)
	ticks(w, 30)

	if screen.locks != 1 {
		t.Errorf("locks = %d, want exactly 1", screen.locks)
	}
}

func TestComingBackCancelsAPendingLock(t *testing.T) {
	// present, two misses to arm the deadline, then back before it fires
	w, screen := newWatcher(t, []bool{true, false, false, true, true, true}, time.Hour)
	ticks(w, 6)

	if screen.locks != 0 {
		t.Errorf("locked %d times despite coming back in time", screen.locks)
	}
	s, _ := state.Read()
	if !s.LockAt.IsZero() {
		t.Errorf("a pending lock survived the device coming back: %v", s.LockAt)
	}
}

func TestGracePeriodIsRespected(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 80*time.Millisecond)

	ticks(w, 4) // arm, then two misses, then one more inside the grace period
	if screen.locks != 0 {
		t.Fatalf("locked before the grace period elapsed")
	}

	time.Sleep(100 * time.Millisecond)
	w.Tick()
	if screen.locks != 1 {
		t.Errorf("locks = %d after the grace period, want 1", screen.locks)
	}
}

func TestOverrideSuppressesLockingButNotLooking(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 0)
	if err := state.SetOverride(true); err != nil {
		t.Fatal(err)
	}

	ticks(w, 20)
	if screen.locks != 0 {
		t.Errorf("locked %d times with override on", screen.locks)
	}

	s, _ := state.Read()
	if !s.Override {
		t.Error("published state should report the override")
	}
	if !s.Seen {
		t.Error("override should not stop the daemon from pinging and reporting")
	}

	// Turning it off lets the pending sequence resume.
	if err := state.SetOverride(false); err != nil {
		t.Fatal(err)
	}
	ticks(w, 3)
	if screen.locks != 1 {
		t.Errorf("locks = %d after clearing the override, want 1", screen.locks)
	}
}

// A locker that fails should be retried, not silently given up on.
func TestAFailedLockIsRetried(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 0)
	screen.err = errors.New("locker exploded")

	ticks(w, 5)
	screen.err = nil
	ticks(w, 3)

	if screen.locks != 1 {
		t.Errorf("locks = %d, want 1 once the locker recovered", screen.locks)
	}
}

func TestDryRunNeverLocks(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 0)
	w.DryRun = true
	ticks(w, 20)

	if screen.locks != 0 {
		t.Errorf("dry run locked %d times", screen.locks)
	}
}

func TestPublishesWhatItSaw(t *testing.T) {
	w, _ := newWatcher(t, []bool{true}, 0)
	w.Tick()

	s, err := state.Read()
	if err != nil {
		t.Fatal(err)
	}
	if s == nil {
		t.Fatal("nothing was published")
	}
	if !s.Present || !s.Seen {
		t.Errorf("present=%v seen=%v, want both true", s.Present, s.Seen)
	}
	if s.Latency.D() != 20*time.Millisecond {
		t.Errorf("latency = %v, want 20ms", s.Latency)
	}
	if s.DeviceMAC != "00:00:5E:00:53:01" || s.DeviceName != "Test" {
		t.Errorf("device not carried through: %+v", s)
	}
	if s.Stale() {
		t.Error("a state published this instant should not be stale")
	}
}

func TestFailureCountResetsOnAnAnswer(t *testing.T) {
	w, _ := newWatcher(t, []bool{true, false, false, true}, time.Hour)
	ticks(w, 4)

	s, _ := state.Read()
	if s.ConsecutiveFailures != 0 {
		t.Errorf("consecutive failures = %d after an answer, want 0", s.ConsecutiveFailures)
	}
}

// A restart while the device is away is exactly when locking matters most, and
// a fresh watcher starts disarmed. Resume is what bridges that.
func TestResumeAcrossARestartStaysArmed(t *testing.T) {
	w, screen := newWatcher(t, []bool{false}, 0)

	prev := &state.State{
		UpdatedAt:  time.Now(),
		DeviceMAC:  w.Cfg.Device.MAC,
		Seen:       true,
		StaleAfter: state.Duration(3 * time.Second),
	}
	if !w.Resume(prev) {
		t.Fatal("Resume declined a state from a moment ago for the same device")
	}

	ticks(w, 4)
	if screen.locks != 1 {
		t.Errorf("locks = %d after resuming armed, want 1", screen.locks)
	}
}

func TestResumeDeclinesWhatItShould(t *testing.T) {
	tests := []struct {
		name string
		prev *state.State
	}{
		{"nothing published", nil},
		{"a different device", &state.State{UpdatedAt: time.Now(), DeviceMAC: "00:00:5E:00:53:09", Seen: true}},
		{"a state from an old session", &state.State{UpdatedAt: time.Now().Add(-time.Hour), DeviceMAC: "00:00:5E:00:53:01", Seen: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, screen := newWatcher(t, []bool{false}, 0)
			if w.Resume(tt.prev) {
				t.Fatal("Resume accepted a state it should have declined")
			}
			ticks(w, 10)
			if screen.locks != 0 {
				t.Errorf("locked %d times after declining to resume", screen.locks)
			}
		})
	}
}

// The previous run had already locked, so there is nothing left to do until the
// device is actually back.
func TestResumeDoesNotRelockAnAlreadyLockedScreen(t *testing.T) {
	w, screen := newWatcher(t, []bool{false}, 0)

	w.Resume(&state.State{
		UpdatedAt: time.Now(),
		DeviceMAC: w.Cfg.Device.MAC,
		Seen:      true,
		Locked:    true,
	})

	ticks(w, 10)
	if screen.locks != 0 {
		t.Errorf("locked %d times over an already-locked screen", screen.locks)
	}
}

// fakeInhibitor holds off a lock for as long as reason is non-empty, and counts
// how often it was asked so the "do not probe under override" rule is testable.
type fakeInhibitor struct {
	reason string
	asked  int
}

func (f *fakeInhibitor) Reason() string {
	f.asked++
	return f.reason
}

// The reason this whole feature exists: over a remote session the device is with
// the user, so "away" must not lock the screen the user is looking at.
func TestInhibitSuppressesLockingButNotLooking(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 0)
	held := &fakeInhibitor{reason: "a VNC client is connected"}
	w.Inhibitor = held

	ticks(w, 20)
	if screen.locks != 0 {
		t.Errorf("locked %d times while a lock was held off", screen.locks)
	}

	s, _ := state.Read()
	if s.InhibitedBy != "a VNC client is connected" {
		t.Errorf("published inhibited_by = %q, want the reason", s.InhibitedBy)
	}
	if !s.Seen {
		t.Error("an inhibit should suppress locking, not pinging")
	}
	if !s.LockAt.IsZero() {
		t.Errorf("a lock was left pending while held off: %v", s.LockAt)
	}
}

// Disconnecting the remote client leaves a machine whose owner is elsewhere, so
// the lock the inhibit was deferring must actually happen.
func TestLockingResumesOnceTheInhibitClears(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 0)
	held := &fakeInhibitor{reason: "a VNC client is connected"}
	w.Inhibitor = held

	ticks(w, 10)
	if screen.locks != 0 {
		t.Fatalf("locked %d times while held off", screen.locks)
	}

	held.reason = ""
	ticks(w, 3) // one to set the deadline, one to pass it
	if screen.locks != 1 {
		t.Errorf("locks = %d after the hold-off cleared, want 1", screen.locks)
	}

	s, _ := state.Read()
	if s.InhibitedBy != "" {
		t.Errorf("inhibited_by = %q after clearing, want empty", s.InhibitedBy)
	}
}

// Every probe shells out, so an override - which already suppresses locking -
// must short-circuit it rather than pay for an answer it cannot act on.
func TestInhibitIsNotProbedWhileOverrideIsOn(t *testing.T) {
	w, _ := newWatcher(t, []bool{true, false}, 0)
	held := &fakeInhibitor{reason: "a VNC client is connected"}
	w.Inhibitor = held

	if err := state.SetOverride(true); err != nil {
		t.Fatal(err)
	}
	ticks(w, 5)
	if held.asked != 0 {
		t.Errorf("inhibitor was probed %d times under an override, want 0", held.asked)
	}

	if err := state.SetOverride(false); err != nil {
		t.Fatal(err)
	}
	w.Tick()
	if held.asked == 0 {
		t.Error("inhibitor should be probed once the override is cleared")
	}
}

// A nil Inhibitor is the "nothing ever holds off a lock" case, and must not
// change behaviour for anyone who has no remote-desktop server installed.
func TestNilInhibitorLocksNormally(t *testing.T) {
	w, screen := newWatcher(t, []bool{true, false}, 0)
	w.Inhibitor = nil
	ticks(w, 5)

	if screen.locks != 1 {
		t.Errorf("locks = %d with no inhibitor, want 1", screen.locks)
	}
}

// awayWatcher is a watcher configured with a backoff, so the interval tests do
// not have to restate the whole config.
func awayWatcher(t *testing.T, answers []bool, interval, awayInterval time.Duration) (*Watcher, *fakeScreen) {
	t.Helper()
	w, screen := newWatcher(t, answers, 0)
	w.Cfg.Ping.Interval = config.Duration(interval)
	w.Cfg.Ping.AwayInterval = config.Duration(awayInterval)
	w.Cfg.Ping.Timeout = config.Duration(interval / 4)
	return w, screen
}

// Paging a device that is not there occupies the adapter for the whole page
// timeout, and a controller that is paging is not scanning - so a fast poll
// against an absent phone is what stops other devices pairing or connecting.
// Once the screen is locked there is nothing left for a fast poll to decide.
func TestBacksOffOnceTheDeviceIsAwayAndTheScreenIsLocked(t *testing.T) {
	w, screen := awayWatcher(t, []bool{true, false}, 5*time.Second, 30*time.Second)

	w.Tick() // present
	if got := w.NextInterval(); got != 5*time.Second {
		t.Fatalf("interval while present = %s, want 5s", got)
	}

	// Threshold is 2 and lock_delay 0: two misses set the deadline, the tick
	// after it locks.
	ticks(w, 3)
	if screen.locks != 1 {
		t.Fatalf("locks = %d, want 1 before measuring the backoff", screen.locks)
	}
	// The locking tick is itself the first backed-off one: it leaves the screen
	// locked with no deadline outstanding, so nothing is waiting on the next
	// answer any more.
	if got := w.NextInterval(); got != 10*time.Second {
		t.Fatalf("interval on the locking tick = %s, want 10s", got)
	}

	want := []time.Duration{20 * time.Second, 30 * time.Second, 30 * time.Second}
	for i, expected := range want {
		w.Tick()
		if got := w.NextInterval(); got != expected {
			t.Errorf("interval after %d backed-off ticks = %s, want %s", i+1, got, expected)
		}
	}
}

// The backoff must never delay a lock, so it stays at the configured rate for
// every tick that could still decide one: before the threshold, and during the
// grace period.
func TestDoesNotBackOffWhileALockIsStillPending(t *testing.T) {
	w, _ := awayWatcher(t, []bool{true, false}, 5*time.Second, 30*time.Second)
	w.Cfg.LockDelay = config.Duration(time.Hour) // keep the lock pending

	ticks(w, 1) // present, arms the watcher
	for i := range 5 {
		w.Tick()
		if got := w.NextInterval(); got != 5*time.Second {
			t.Fatalf("interval on away tick %d = %s, want the configured 5s while a lock is pending", i+1, got)
		}
	}
	if w.lockAt.IsZero() {
		t.Fatal("expected a pending lock to be what held the interval down")
	}
}

// A phone that comes back has to be noticed at full speed again.
func TestBackoffResetsWhenTheDeviceAnswersAgain(t *testing.T) {
	w, _ := awayWatcher(t, []bool{true, false, false, false, false, true}, 5*time.Second, 30*time.Second)

	ticks(w, 5)
	if w.NextInterval() == 5*time.Second {
		t.Fatal("expected the interval to have backed off before the device returned")
	}

	w.Tick() // the device answers
	if got := w.NextInterval(); got != 5*time.Second {
		t.Errorf("interval after the device returned = %s, want 5s", got)
	}
}

// A backed-off tick is a deliberately slow tick, not a dead daemon: if
// StaleAfter kept measuring against the configured interval, the bar would
// report the daemon as not running every time the backoff passed 3x.
func TestPublishedStalenessTracksTheBackedOffInterval(t *testing.T) {
	w, _ := awayWatcher(t, []bool{true, false}, 5*time.Second, 30*time.Second)

	ticks(w, 6) // present, lock, then back off to the 30s cap

	s, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read: %v", err)
	}
	if want := 3 * w.NextInterval(); s.StaleAfter.D() != want {
		t.Errorf("StaleAfter = %s, want %s (3x the interval actually in force)", s.StaleAfter, want)
	}
	if s.Stale() {
		t.Error("a state published on a backed-off tick must not read as stale")
	}
}

// away_interval: 0 is how a user turns the backoff off.
func TestNoBackoffWhenAwayIntervalIsUnset(t *testing.T) {
	w, _ := awayWatcher(t, []bool{true, false}, 5*time.Second, 0)

	ticks(w, 6)
	if got := w.NextInterval(); got != 5*time.Second {
		t.Errorf("interval with away_interval unset = %s, want the configured 5s", got)
	}
}
