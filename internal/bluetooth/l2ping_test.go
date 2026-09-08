package bluetooth

import (
	"errors"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Addresses here come from the RFC 7042 documentation range, 00:00:5E:00:53:xx.

func TestParseMACToBytes(t *testing.T) {
	tests := []struct {
		name    string
		mac     string
		want    [6]byte
		wantErr bool
	}{
		{
			name: "documentation address",
			mac:  "00:00:5E:00:53:01",
			want: [6]byte{0x00, 0x00, 0x5E, 0x00, 0x53, 0x01},
		},
		{
			name: "already normalised placeholder",
			mac:  "AA:BB:CC:DD:EE:FF",
			want: [6]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF},
		},
		{name: "not an address", mac: "invalid", wantErr: true},
		{name: "too few octets", mac: "00:11:22:33:44", wantErr: true},
		{name: "too many octets", mac: "00:11:22:33:44:55:66", wantErr: true},
		{name: "octet is not hex", mac: "ZZ:ZZ:ZZ:ZZ:ZZ:ZZ", wantErr: true},
		{name: "single-digit octet", mac: "0:11:22:33:44:55", wantErr: true},
		{name: "empty", mac: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseMACToBytes(tt.mac)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseMACToBytes(%q) = %v, want an error", tt.mac, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseMACToBytes(%q): %v", tt.mac, err)
			}
			if got != tt.want {
				t.Errorf("parseMACToBytes(%q) = %v, want %v", tt.mac, got, tt.want)
			}
		})
	}
}

func TestNormalizeMAC(t *testing.T) {
	tests := []struct{ in, want string }{
		{"00:00:5e:00:53:01", "00:00:5E:00:53:01"},
		{"00-00-5E-00-53-01", "00:00:5E:00:53:01"},
		{"  00:00:5E:00:53:01  ", "00:00:5E:00:53:01"},
	}
	for _, tt := range tests {
		if got := NormalizeMAC(tt.in); got != tt.want {
			t.Errorf("NormalizeMAC(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestValidateMAC(t *testing.T) {
	for _, mac := range []string{"00:00:5E:00:53:01", "00-00-5e-00-53-01"} {
		if !ValidateMAC(mac) {
			t.Errorf("ValidateMAC(%q) = false, want true", mac)
		}
	}
	for _, mac := range []string{"", "invalid", "00:11:22:33:44", "GG:11:22:33:44:55"} {
		if ValidateMAC(mac) {
			t.Errorf("ValidateMAC(%q) = true, want false", mac)
		}
	}
}

func TestNewPinger_RejectsBadMAC(t *testing.T) {
	for _, mac := range []string{"invalid", "00:11:22:33:44", "", "00:11:22:33:44:55:66"} {
		t.Run(mac, func(t *testing.T) {
			pinger, err := NewPinger(mac)
			if err == nil {
				t.Fatalf("NewPinger(%q) = %+v, want an error", mac, pinger)
			}
			if pinger != nil {
				t.Errorf("NewPinger(%q) returned a pinger alongside its error", mac)
			}
		})
	}
}

func TestNewPinger_NormalizesAndParses(t *testing.T) {
	tests := []struct {
		name     string
		mac      string
		wantMAC  string
		wantAddr [6]byte
	}{
		{
			name:     "lowercase is upper-cased",
			mac:      "00:00:5e:00:53:01",
			wantMAC:  "00:00:5E:00:53:01",
			wantAddr: [6]byte{0x00, 0x00, 0x5E, 0x00, 0x53, 0x01},
		},
		{
			name:     "dashes become colons",
			mac:      "00-00-5E-00-53-02",
			wantMAC:  "00:00:5E:00:53:02",
			wantAddr: [6]byte{0x00, 0x00, 0x5E, 0x00, 0x53, 0x02},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pinger, err := NewPinger(tt.mac)
			if err != nil {
				t.Fatalf("NewPinger(%q): %v", tt.mac, err)
			}
			if pinger.MAC() != tt.wantMAC {
				t.Errorf("MAC() = %q, want %q", pinger.MAC(), tt.wantMAC)
			}
			if pinger.addr != tt.wantAddr {
				t.Errorf("addr = %v, want %v", pinger.addr, tt.wantAddr)
			}
			if pinger.timeout != defaultTimeout {
				t.Errorf("timeout = %v, want the default %v", pinger.timeout, defaultTimeout)
			}
		})
	}
}

func TestPinger_SetTimeout(t *testing.T) {
	pinger, err := NewPinger("00:00:5E:00:53:01")
	if err != nil {
		t.Fatalf("NewPinger: %v", err)
	}
	pinger.SetTimeout(5 * time.Second)
	if pinger.timeout != 5*time.Second {
		t.Errorf("timeout = %v, want 5s", pinger.timeout)
	}
}

// The kernel reads sockaddr_l2 by offset, so its size must match exactly.
func TestSockaddrL2Size(t *testing.T) {
	const kernelSize = 14
	if got := int(unsafe.Sizeof(sockaddrL2{})); got != kernelSize {
		t.Errorf("sizeof(sockaddrL2) = %d, want %d", got, kernelSize)
	}
}

// The wait/EINTR tests use a pipe rather than an L2CAP socket: the behaviour
// under test is how the poll loop treats deadlines and interrupting signals,
// which has nothing to do with Bluetooth and needs no adapter.

func TestWaitReturnsWhenTheFDBecomesReadable(t *testing.T) {
	var fds [2]int
	if err := unix.Pipe(fds[:]); err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])

	if _, err := unix.Write(fds[1], []byte("x")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := wait(fds[0], unix.POLLIN, time.Now().Add(time.Second)); err != nil {
		t.Errorf("wait on a readable fd: %v", err)
	}
}

func TestWaitTimesOutRatherThanBlocking(t *testing.T) {
	var fds [2]int
	if err := unix.Pipe(fds[:]); err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])

	start := time.Now()
	err := wait(fds[0], unix.POLLIN, start.Add(50*time.Millisecond))
	if !errors.Is(err, unix.ETIMEDOUT) {
		t.Fatalf("wait on an idle fd = %v, want ETIMEDOUT", err)
	}
	if elapsed := time.Since(start); elapsed < 40*time.Millisecond {
		t.Errorf("wait returned after %s, want it to have honoured the deadline", elapsed)
	}
}

// An expired deadline must not be handed to poll: a negative timeout means
// "block forever", which would hang the daemon rather than miss a ping.
func TestWaitWithAnExpiredDeadlineDoesNotBlock(t *testing.T) {
	var fds [2]int
	if err := unix.Pipe(fds[:]); err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])

	done := make(chan error, 1)
	go func() { done <- wait(fds[0], unix.POLLIN, time.Now().Add(-time.Second)) }()

	select {
	case err := <-done:
		if !errors.Is(err, unix.ETIMEDOUT) {
			t.Errorf("wait past its deadline = %v, want ETIMEDOUT", err)
		}
	case <-time.After(time.Second):
		t.Fatal("wait blocked on an already-expired deadline")
	}
}

// The bug this guards: the Go runtime preempts goroutines with SIGURG, so a
// blocking syscall here is interrupted routinely. Counting EINTR as a missed
// ping reported an absent device while the phone was on the desk - and left the
// interrupted page running, so the next tick got EALREADY/EINPROGRESS too.
//
// The signal has to reach the thread that is actually inside poll, so this
// pins the waiting goroutine to its thread and uses tgkill on that tid. A
// process-directed kill would be delivered to any thread and usually miss.
func TestWaitSurvivesSignalsThatInterruptPoll(t *testing.T) {
	var fds [2]int
	if err := unix.Pipe(fds[:]); err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])

	tids := make(chan int, 1)
	result := make(chan error, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		tids <- unix.Gettid()
		result <- wait(fds[0], unix.POLLIN, time.Now().Add(5*time.Second))
	}()

	tid := <-tids
	pid := unix.Getpid()

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				_ = unix.Tgkill(pid, tid, unix.SIGURG)
				time.Sleep(time.Millisecond)
			}
		}
	}()

	// The write lands well after the signals start, so the wait has to survive
	// many interruptions before the fd is readable.
	time.Sleep(100 * time.Millisecond)
	if _, err := unix.Write(fds[1], []byte("x")); err != nil {
		t.Fatalf("write: %v", err)
	}

	err := <-result
	close(stop)
	<-done

	if err != nil {
		t.Errorf("wait under repeated signals = %v, want it to retry and succeed", err)
	}
}

// A Pinger must report a clean error rather than hanging or panicking when the
// address is one nothing will ever answer.
func TestPingAgainstAnUnreachableAddressFailsWithinTheTimeout(t *testing.T) {
	p, err := NewPinger("00:00:5E:00:53:01")
	if err != nil {
		t.Fatalf("NewPinger: %v", err)
	}
	p.SetTimeout(300 * time.Millisecond)

	start := time.Now()
	res := p.Ping()
	if res.Success {
		t.Fatal("a documentation-range address answered an echo request")
	}
	if res.Err == nil {
		t.Fatal("Ping reported neither success nor an error")
	}
	// No adapter, or no CAP_NET_RAW, is a legitimate outcome here; the point is
	// that it is reported promptly rather than blocking the daemon's tick.
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Ping took %s against an unreachable address", elapsed)
	}
}
