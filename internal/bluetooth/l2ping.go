package bluetooth

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	afBluetooth   = 31 // AF_BLUETOOTH
	btprotoL2CAP  = 0  // BTPROTO_L2CAP
	l2capEchoReq  = 0x08
	l2capEchoRsp  = 0x09
	defaultTimeout = 2 * time.Second
)

// PingResult holds the outcome of an L2CAP echo request.
type PingResult struct {
	Success bool
	Latency time.Duration
	Error   error
}

// L2Pinger sends L2CAP echo requests to a Bluetooth device for proximity detection.
type L2Pinger struct {
	mac     string
	addr    [6]byte
	timeout time.Duration
}

// sockaddrL2 matches Linux's struct sockaddr_l2.
type sockaddrL2 struct {
	Family   uint16
	PSM      uint16
	BDAddr   [6]byte
	CID      uint16
	AddrType uint8
	_        [1]byte // padding
}

// NewL2Pinger creates a new L2Pinger for the given MAC address.
// The MAC is validated and parsed using the existing ValidateMAC and ParseMAC functions.
func NewL2Pinger(mac string) (*L2Pinger, error) {
	normalized := ParseMAC(mac)
	if !ValidateMAC(normalized) {
		return nil, fmt.Errorf("invalid MAC address: %s", mac)
	}

	addr, err := parseMACToBytes(normalized)
	if err != nil {
		return nil, fmt.Errorf("failed to parse MAC address: %w", err)
	}

	return &L2Pinger{
		mac:     normalized,
		addr:    addr,
		timeout: defaultTimeout,
	}, nil
}

// SetTimeout sets the timeout for ping operations.
func (p *L2Pinger) SetTimeout(d time.Duration) {
	p.timeout = d
}

// Ping sends an L2CAP echo request to the remote device and returns the result.
// Requires CAP_NET_RAW capability or root privileges.
func (p *L2Pinger) Ping() PingResult {
	// Create raw Bluetooth L2CAP socket
	fd, err := unix.Socket(afBluetooth, unix.SOCK_RAW, btprotoL2CAP)
	if err != nil {
		return PingResult{Error: fmt.Errorf("failed to create socket: %w", err)}
	}
	defer unix.Close(fd)

	// Set send and receive timeouts
	tv := unix.NsecToTimeval(p.timeout.Nanoseconds())
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv); err != nil {
		return PingResult{Error: fmt.Errorf("failed to set receive timeout: %w", err)}
	}
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_SNDTIMEO, &tv); err != nil {
		return PingResult{Error: fmt.Errorf("failed to set send timeout: %w", err)}
	}

	// Bind to local adapter (all zeros = any adapter)
	localAddr := sockaddrL2{
		Family: afBluetooth,
	}
	localBytes := sockaddrToBytes(&localAddr)
	if err := bind(fd, localBytes); err != nil {
		return PingResult{Error: fmt.Errorf("failed to bind: %w", err)}
	}

	// Connect to remote device
	// BlueZ convention: MAC bytes are stored in reverse order in sockaddr_l2
	remoteAddr := sockaddrL2{
		Family: afBluetooth,
	}
	for i := range 6 {
		remoteAddr.BDAddr[i] = p.addr[5-i]
	}
	remoteBytes := sockaddrToBytes(&remoteAddr)
	if err := connect(fd, remoteBytes); err != nil {
		return PingResult{Error: fmt.Errorf("failed to connect: %w", err)}
	}

	// Build L2CAP echo request packet
	// Header: opcode (1 byte) + identifier (1 byte) + length (2 bytes, little-endian)
	payload := []byte("lockiducky")
	pktLen := 4 + len(payload)
	pkt := make([]byte, pktLen)
	pkt[0] = l2capEchoReq                                  // opcode
	pkt[1] = 1                                              // identifier
	binary.LittleEndian.PutUint16(pkt[2:4], uint16(len(payload))) // data length
	copy(pkt[4:], payload)

	// Send echo request and measure latency
	start := time.Now()
	if _, err := unix.Write(fd, pkt); err != nil {
		return PingResult{Error: fmt.Errorf("failed to send echo request: %w", err)}
	}

	// Read responses, skipping L2CAP signaling packets from connection setup
	// (e.g. Information Request/Response 0x0a/0x0b) until we get our echo response.
	// Limit iterations to prevent unbounded spinning if we only get non-echo packets.
	const maxReadAttempts = 10
	buf := make([]byte, 1024)
	for range maxReadAttempts {
		n, err := unix.Read(fd, buf)
		latency := time.Since(start)
		if err != nil {
			return PingResult{Error: fmt.Errorf("failed to read echo response: %w", err)}
		}
		if n < 1 {
			continue
		}
		// Got our echo response
		if buf[0] == l2capEchoRsp {
			return PingResult{Success: true, Latency: latency}
		}
		// Skip other L2CAP signaling packets (info req/rsp, etc.)
	}
	return PingResult{Error: fmt.Errorf("no echo response after %d read attempts", maxReadAttempts)}
}

// parseMACToBytes converts a colon-separated MAC address string to a 6-byte array.
func parseMACToBytes(mac string) ([6]byte, error) {
	var addr [6]byte
	parts := strings.Split(mac, ":")
	if len(parts) != 6 {
		return addr, fmt.Errorf("MAC address must have 6 octets, got %d", len(parts))
	}
	for i, part := range parts {
		b, err := hex.DecodeString(part)
		if err != nil {
			return addr, fmt.Errorf("invalid hex octet %q: %w", part, err)
		}
		if len(b) != 1 {
			return addr, fmt.Errorf("octet %q decoded to %d bytes, expected 1", part, len(b))
		}
		addr[i] = b[0]
	}
	return addr, nil
}

// sockaddrToBytes converts a sockaddrL2 struct to a raw byte slice for syscalls.
// SAFETY: The returned slice aliases the struct's memory. The caller must ensure
// the struct outlives the slice (i.e., the struct must not be garbage collected
// while the slice is in use). In practice this is safe because we only pass the
// slice to bind/connect syscalls within the same Ping() call where sa is stack-allocated.
func sockaddrToBytes(sa *sockaddrL2) []byte {
	size := unsafe.Sizeof(*sa)
	return unsafe.Slice((*byte)(unsafe.Pointer(sa)), size)
}

// bind wraps the bind syscall with a raw sockaddr byte slice.
func bind(fd int, sa []byte) error {
	_, _, errno := unix.Syscall(
		unix.SYS_BIND,
		uintptr(fd),
		uintptr(unsafe.Pointer(&sa[0])),
		uintptr(len(sa)),
	)
	if errno != 0 {
		return errno
	}
	return nil
}

// connect wraps the connect syscall with a raw sockaddr byte slice.
func connect(fd int, sa []byte) error {
	_, _, errno := unix.Syscall(
		unix.SYS_CONNECT,
		uintptr(fd),
		uintptr(unsafe.Pointer(&sa[0])),
		uintptr(len(sa)),
	)
	if errno != 0 {
		return errno
	}
	return nil
}
