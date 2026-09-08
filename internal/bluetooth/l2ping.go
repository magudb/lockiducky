// Package bluetooth detects a device's presence with L2CAP echo requests.
//
// This is what `l2ping` does: open a raw AF_BLUETOOTH socket, connect to the
// remote address, send an L2CAP ECHO_REQUEST and wait for the ECHO_RESPONSE.
// Unlike an RSSI scan it works against an iPhone, which does not advertise a
// usable signal strength to Linux.
//
// The socket is non-blocking and every wait goes through poll, because the Go
// runtime preempts goroutines with SIGURG: a blocking syscall here is
// interrupted routinely, and EINTR says nothing about where the device is.
//
// The socket is raw, so the process needs CAP_NET_RAW:
//
//	sudo setcap cap_net_raw+ep /usr/local/bin/lockiducky
package bluetooth

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	afBluetooth  = 31 // AF_BLUETOOTH
	btprotoL2CAP = 0  // BTPROTO_L2CAP

	l2capEchoReq = 0x08
	l2capEchoRsp = 0x09

	defaultTimeout = 2 * time.Second
)

// ErrPermission is returned when the kernel refuses the raw socket, which
// almost always means the binary is missing CAP_NET_RAW.
var ErrPermission = errors.New("permission denied opening a raw Bluetooth socket " +
	"(run: sudo setcap cap_net_raw+ep $(command -v lockiducky))")

// Result is the outcome of a single echo request.
type Result struct {
	Success bool
	Latency time.Duration
	Err     error
}

// Pinger sends L2CAP echo requests to one device.
type Pinger struct {
	mac     string
	addr    [6]byte
	timeout time.Duration
}

// sockaddrL2 mirrors Linux's struct sockaddr_l2.
type sockaddrL2 struct {
	Family   uint16
	PSM      uint16
	BDAddr   [6]byte
	CID      uint16
	AddrType uint8
	_        [1]byte // tail padding, so Sizeof matches the kernel's 14 bytes
}

// NewPinger validates and normalises the MAC, and returns a Pinger for it.
func NewPinger(mac string) (*Pinger, error) {
	normalized := NormalizeMAC(mac)
	addr, err := parseMACToBytes(normalized)
	if err != nil {
		return nil, err
	}
	return &Pinger{mac: normalized, addr: addr, timeout: defaultTimeout}, nil
}

// MAC returns the normalised address being pinged.
func (p *Pinger) MAC() string { return p.mac }

// SetTimeout bounds a single Ping, including its retries.
func (p *Pinger) SetTimeout(d time.Duration) { p.timeout = d }

// Ping sends one echo request and waits for the matching response.
func (p *Pinger) Ping() Result {
	// SOCK_CLOEXEC matters: the daemon shells out for its inhibit checks on
	// every tick, and a leaked L2CAP fd would keep the connection alive in a
	// child. SOCK_NONBLOCK puts every wait under our own deadline.
	fd, err := unix.Socket(afBluetooth, unix.SOCK_RAW|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, btprotoL2CAP)
	if err != nil {
		if errors.Is(err, unix.EPERM) || errors.Is(err, unix.EACCES) {
			return Result{Err: ErrPermission}
		}
		return Result{Err: fmt.Errorf("open socket: %w", err)}
	}
	defer unix.Close(fd)

	// An all-zero address binds to whichever adapter the kernel picks.
	local := sockaddrL2{Family: afBluetooth}
	if err := sockaddrCall(unix.SYS_BIND, fd, &local); err != nil {
		return Result{Err: fmt.Errorf("bind: %w", err)}
	}

	// BlueZ stores the address little-endian in sockaddr_l2.
	remote := sockaddrL2{Family: afBluetooth}
	for i := range remote.BDAddr {
		remote.BDAddr[i] = p.addr[len(p.addr)-1-i]
	}

	start := time.Now()
	deadline := start.Add(p.timeout)

	if err := connect(fd, &remote, deadline); err != nil {
		switch {
		case errors.Is(err, unix.EPERM), errors.Is(err, unix.EACCES):
			return Result{Err: ErrPermission}
		case errors.Is(err, unix.ETIMEDOUT):
			return Result{Err: fmt.Errorf("connect to %s: no answer within %s", p.mac, p.timeout)}
		default:
			return Result{Err: fmt.Errorf("connect to %s: %w", p.mac, err)}
		}
	}

	// L2CAP signalling header: opcode, identifier, little-endian payload length.
	payload := []byte("lockiducky")
	pkt := make([]byte, 4+len(payload))
	pkt[0] = l2capEchoReq
	pkt[1] = 1
	binary.LittleEndian.PutUint16(pkt[2:4], uint16(len(payload)))
	copy(pkt[4:], payload)

	if err := write(fd, pkt, deadline); err != nil {
		return Result{Err: fmt.Errorf("send echo request: %w", err)}
	}

	// Connection setup leaves other signalling packets (information request and
	// response, 0x0a/0x0b) queued ahead of our echo response, so read past them
	// until the deadline rather than treating the first packet as the answer.
	buf := make([]byte, 1024)
	for {
		if err := wait(fd, unix.POLLIN, deadline); err != nil {
			if errors.Is(err, unix.ETIMEDOUT) {
				return Result{Err: fmt.Errorf("no echo response from %s within %s", p.mac, p.timeout)}
			}
			return Result{Err: fmt.Errorf("wait for echo response: %w", err)}
		}
		n, err := unix.Read(fd, buf)
		if err != nil {
			if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
				continue
			}
			return Result{Err: fmt.Errorf("read echo response: %w", err)}
		}
		if n > 0 && buf[0] == l2capEchoRsp {
			return Result{Success: true, Latency: time.Since(start)}
		}
	}
}

// connect pages the remote device and waits for the link to come up.
//
// On a non-blocking socket connect returns straight away and the page runs in
// the background, so the result arrives as writability. Calling connect a
// second time would only ever answer EALREADY - which is what made an
// interrupted connect look like an absent device, and left the controller
// paging into the next tick.
func connect(fd int, remote *sockaddrL2, deadline time.Time) error {
	err := sockaddrCall(unix.SYS_CONNECT, fd, remote)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, unix.EINPROGRESS), errors.Is(err, unix.EINTR), errors.Is(err, unix.EALREADY):
		// The page is in flight; fall through and wait for it.
	default:
		return err
	}

	if err := wait(fd, unix.POLLOUT, deadline); err != nil {
		return err
	}

	errno, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ERROR)
	if err != nil {
		return fmt.Errorf("read socket error: %w", err)
	}
	if errno != 0 {
		return unix.Errno(errno)
	}
	return nil
}

// write sends one packet, waiting for room if the socket is not ready yet.
func write(fd int, pkt []byte, deadline time.Time) error {
	for {
		_, err := unix.Write(fd, pkt)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, unix.EINTR):
			// Retry immediately: nothing was sent.
		case errors.Is(err, unix.EAGAIN):
			if err := wait(fd, unix.POLLOUT, deadline); err != nil {
				return err
			}
		default:
			return err
		}
	}
}

// wait blocks until the socket is ready or the deadline passes, restarting the
// wait when a signal interrupts it. It returns ETIMEDOUT on expiry.
func wait(fd int, events int16, deadline time.Time) error {
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return unix.ETIMEDOUT
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: events}}
		n, err := unix.Poll(fds, int(remaining.Milliseconds()))
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue // Go's scheduler preempts with SIGURG; not a Bluetooth event.
			}
			return err
		}
		if n == 0 {
			return unix.ETIMEDOUT
		}
		return nil
	}
}

// NormalizeMAC upper-cases the address and accepts dashes as separators.
func NormalizeMAC(mac string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(mac), "-", ":"))
}

// ValidateMAC reports whether mac is a well-formed six-octet address.
func ValidateMAC(mac string) bool {
	_, err := parseMACToBytes(NormalizeMAC(mac))
	return err == nil
}

func parseMACToBytes(mac string) ([6]byte, error) {
	var addr [6]byte
	parts := strings.Split(mac, ":")
	if len(parts) != len(addr) {
		return addr, fmt.Errorf("invalid MAC address %q: want 6 octets, got %d", mac, len(parts))
	}
	for i, part := range parts {
		if len(part) != 2 {
			return addr, fmt.Errorf("invalid MAC address %q: octet %q is not two hex digits", mac, part)
		}
		b, err := hex.DecodeString(part)
		if err != nil {
			return addr, fmt.Errorf("invalid MAC address %q: octet %q: %w", mac, part, err)
		}
		addr[i] = b[0]
	}
	return addr, nil
}

// sockaddrCall issues bind/connect, which take a sockaddr the x/sys wrappers
// cannot express for AF_BLUETOOTH.
func sockaddrCall(trap uintptr, fd int, sa *sockaddrL2) error {
	_, _, errno := unix.Syscall(trap, uintptr(fd), uintptr(unsafe.Pointer(sa)), unsafe.Sizeof(*sa))
	if errno != 0 {
		return errno
	}
	return nil
}
