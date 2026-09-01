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
