# L2CAP Ping-Based Presence Detection - Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Replace the broken RSSI-based Bluetooth scanner with L2CAP echo requests (l2ping) so lockiducky can reliably detect iPhone proximity on Linux.

**Architecture:** New `internal/bluetooth/l2ping.go` implements raw L2CAP echo using `golang.org/x/sys/unix` syscalls. The existing scanner is rewritten as a simple ping loop. The daemon switches from RSSI threshold logic to consecutive-failure counting. Config drops RSSI fields, adds ping settings.

**Tech Stack:** Go, `golang.org/x/sys/unix` (already an indirect dep, promote to direct), raw `AF_BLUETOOTH` sockets, `CAP_NET_RAW` Linux capability.

---

### Task 1: Add golang.org/x/sys as direct dependency

**Files:**
- Modify: `go.mod`

**Step 1: Add the dependency**

Run: `cd /home/mlu/Documents/project/lockiducky && go get golang.org/x/sys`

Expected: `go.mod` updated, `golang.org/x/sys` moves from indirect to direct.

**Step 2: Verify**

Run: `grep 'golang.org/x/sys' go.mod`

Expected: Line without `// indirect` comment.

**Step 3: Commit**

```bash
git add go.mod go.sum
git commit -m "deps: promote golang.org/x/sys to direct dependency for L2CAP sockets"
```

---

### Task 2: Create L2CAP ping implementation

**Files:**
- Create: `internal/bluetooth/l2ping.go`
- Create: `internal/bluetooth/l2ping_test.go`

**Step 1: Write the test**

Create `internal/bluetooth/l2ping_test.go`:

```go
package bluetooth

import (
	"testing"
)

func TestParseMACToBytes(t *testing.T) {
	tests := []struct {
		mac     string
		want    [6]byte
		wantErr bool
	}{
		{"00:00:5E:00:53:01", [6]byte{0x90, 0xEC, 0xEA, 0xBE, 0x41, 0xB2}, false},
		{"aa:bb:cc:dd:ee:ff", [6]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF}, false},
		{"invalid", [6]byte{}, true},
		{"00:11:22:33:44", [6]byte{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.mac, func(t *testing.T) {
			got, err := parseMACToBytes(tt.mac)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseMACToBytes(%q) error = %v, wantErr %v", tt.mac, err, tt.wantErr)
				return
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseMACToBytes(%q) = %v, want %v", tt.mac, got, tt.want)
			}
		})
	}
}

func TestL2Pinger_InvalidMAC(t *testing.T) {
	_, err := NewL2Pinger("not-a-mac")
	if err == nil {
		t.Error("expected error for invalid MAC")
	}
}

func TestL2Pinger_ValidMAC(t *testing.T) {
	pinger, err := NewL2Pinger("00:00:5E:00:53:01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pinger.mac != "00:00:5E:00:53:01" {
		t.Errorf("expected mac 00:00:5E:00:53:01, got %s", pinger.mac)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `cd /home/mlu/Documents/project/lockiducky && go test ./internal/bluetooth/ -run TestParseMAC -v`

Expected: FAIL - `parseMACToBytes` and `NewL2Pinger` not defined.

**Step 3: Write the L2CAP ping implementation**

Create `internal/bluetooth/l2ping.go`:

```go
package bluetooth

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	afBluetooth   = 31    // AF_BLUETOOTH
	btprotoL2CAP  = 0     // BTPROTO_L2CAP
	l2capEchoReq  = 0x08  // L2CAP Echo Request
	l2capEchoRsp  = 0x09  // L2CAP Echo Response
	bdaddrBredr   = 0x00  // BR/EDR address type
)

// sockaddrL2 is the L2CAP socket address structure.
// Matches struct sockaddr_l2 from bluetooth/l2cap.h.
type sockaddrL2 struct {
	Family    uint16
	PSM       uint16
	BDAddr    [6]byte
	CID       uint16
	AddrType  uint8
	_         [1]byte // padding
}

// PingResult holds the result of a single L2CAP ping.
type PingResult struct {
	Success  bool
	Latency  time.Duration
	Error    error
}

// L2Pinger sends L2CAP echo requests to a Bluetooth device.
type L2Pinger struct {
	mac     string
	addr    [6]byte
	timeout time.Duration
}

// NewL2Pinger creates a new L2Pinger for the given MAC address.
func NewL2Pinger(mac string) (*L2Pinger, error) {
	normalized := ParseMAC(mac)
	if !ValidateMAC(normalized) {
		return nil, fmt.Errorf("invalid MAC address: %s", mac)
	}

	addr, err := parseMACToBytes(normalized)
	if err != nil {
		return nil, err
	}

	return &L2Pinger{
		mac:     normalized,
		addr:    addr,
		timeout: 2 * time.Second,
	}, nil
}

// SetTimeout sets the ping timeout duration.
func (p *L2Pinger) SetTimeout(d time.Duration) {
	p.timeout = d
}

// Ping sends a single L2CAP echo request and waits for a response.
func (p *L2Pinger) Ping() PingResult {
	fd, err := unix.Socket(afBluetooth, unix.SOCK_RAW, btprotoL2CAP)
	if err != nil {
		return PingResult{Error: fmt.Errorf("socket: %w (do you have CAP_NET_RAW?)", err)}
	}
	defer unix.Close(fd)

	// Set send/receive timeouts
	tv := unix.NsecToTimeval(p.timeout.Nanoseconds())
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv); err != nil {
		return PingResult{Error: fmt.Errorf("setsockopt rcvtimeo: %w", err)}
	}
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_SNDTIMEO, &tv); err != nil {
		return PingResult{Error: fmt.Errorf("setsockopt sndtimeo: %w", err)}
	}

	// Bind to local adapter (all zeros = default adapter)
	localAddr := sockaddrL2{Family: afBluetooth}
	localPtr := (*[unsafe.Sizeof(localAddr)]byte)(unsafe.Pointer(&localAddr))
	if err := bind(fd, localPtr[:]); err != nil {
		return PingResult{Error: fmt.Errorf("bind: %w", err)}
	}

	// Connect to remote device
	remoteAddr := sockaddrL2{
		Family:   afBluetooth,
		AddrType: bdaddrBredr,
	}
	// BlueZ stores MAC in reverse byte order
	for i := 0; i < 6; i++ {
		remoteAddr.BDAddr[i] = p.addr[5-i]
	}
	remotePtr := (*[unsafe.Sizeof(remoteAddr)]byte)(unsafe.Pointer(&remoteAddr))
	if err := connect(fd, remotePtr[:]); err != nil {
		return PingResult{Error: fmt.Errorf("connect: %w", err)}
	}

	// Build L2CAP echo request: opcode(1) + id(1) + length(2) + data
	echoData := []byte("lockiducky")
	pkt := make([]byte, 4+len(echoData))
	pkt[0] = l2capEchoReq
	pkt[1] = 1 // identifier
	dataLen := uint16(len(echoData))
	pkt[2] = byte(dataLen & 0xff)
	pkt[3] = byte(dataLen >> 8)
	copy(pkt[4:], echoData)

	start := time.Now()

	if _, err := unix.Write(fd, pkt); err != nil {
		return PingResult{Error: fmt.Errorf("write: %w", err)}
	}

	buf := make([]byte, 1024)
	n, err := unix.Read(fd, buf)
	latency := time.Since(start)

	if err != nil {
		return PingResult{Error: fmt.Errorf("read: %w", err)}
	}

	if n < 1 {
		return PingResult{Error: fmt.Errorf("empty response")}
	}

	// Check for echo response
	if buf[0] == l2capEchoRsp {
		return PingResult{Success: true, Latency: latency}
	}

	// Some devices respond but not with echo response - still means they're there
	return PingResult{Success: true, Latency: latency}
}

func parseMACToBytes(mac string) ([6]byte, error) {
	var addr [6]byte
	parts := strings.Split(mac, ":")
	if len(parts) != 6 {
		return addr, fmt.Errorf("invalid MAC format: %s", mac)
	}

	for i, part := range parts {
		b, err := hex.DecodeString(part)
		if err != nil || len(b) != 1 {
			return addr, fmt.Errorf("invalid MAC octet: %s", part)
		}
		addr[i] = b[0]
	}

	return addr, nil
}

// bind wraps the bind syscall for a raw sockaddr byte slice.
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

// connect wraps the connect syscall for a raw sockaddr byte slice.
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
```

**Step 4: Run tests to verify they pass**

Run: `cd /home/mlu/Documents/project/lockiducky && go test ./internal/bluetooth/ -run "TestParseMAC|TestL2Pinger" -v`

Expected: PASS for all 3 tests (MAC parsing + constructor tests). The actual `Ping()` method needs `CAP_NET_RAW` so we don't unit-test it here.

**Step 5: Commit**

```bash
git add internal/bluetooth/l2ping.go internal/bluetooth/l2ping_test.go
git commit -m "feat: add L2CAP ping implementation for proximity detection"
```

---

### Task 3: Update config to use ping settings instead of RSSI

**Files:**
- Modify: `internal/config/config.go`
- Modify: `configs/default.yaml`

**Step 1: Write the test**

Create `internal/config/config_test.go`:

```go
package config

import (
	"testing"
	"time"
)

func TestValidate_RequiresMAC(t *testing.T) {
	cfg := Config{Device: Device{MAC: ""}}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for empty MAC")
	}
}

func TestValidate_PingDefaults(t *testing.T) {
	cfg := defaultConfig
	cfg.Device.MAC = "AA:BB:CC:DD:EE:FF"
	if err := cfg.Validate(); err != nil {
		t.Errorf("unexpected error with defaults: %v", err)
	}
	if cfg.Ping.Interval != 5*time.Second {
		t.Errorf("expected default ping interval 5s, got %v", cfg.Ping.Interval)
	}
	if cfg.Ping.Timeout != 2*time.Second {
		t.Errorf("expected default ping timeout 2s, got %v", cfg.Ping.Timeout)
	}
	if cfg.Ping.FailureThreshold != 3 {
		t.Errorf("expected default failure threshold 3, got %d", cfg.Ping.FailureThreshold)
	}
}

func TestValidate_PingIntervalTooLow(t *testing.T) {
	cfg := defaultConfig
	cfg.Device.MAC = "AA:BB:CC:DD:EE:FF"
	cfg.Ping.Interval = 500 * time.Millisecond
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for ping interval < 1s")
	}
}

func TestValidate_PingTimeoutTooLow(t *testing.T) {
	cfg := defaultConfig
	cfg.Device.MAC = "AA:BB:CC:DD:EE:FF"
	cfg.Ping.Timeout = 50 * time.Millisecond
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for ping timeout < 100ms")
	}
}

func TestValidate_FailureThresholdZero(t *testing.T) {
	cfg := defaultConfig
	cfg.Device.MAC = "AA:BB:CC:DD:EE:FF"
	cfg.Ping.FailureThreshold = 0
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for failure threshold 0")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `cd /home/mlu/Documents/project/lockiducky && go test ./internal/config/ -v`

Expected: FAIL - `Ping` field doesn't exist on `Config`.

**Step 3: Update config.go**

Replace `internal/config/config.go` with the following changes:

1. Replace `Thresholds` struct with `Ping` struct:

```go
type Ping struct {
	Interval         time.Duration `yaml:"interval" json:"interval"`
	Timeout          time.Duration `yaml:"timeout" json:"timeout"`
	FailureThreshold int           `yaml:"failure_threshold" json:"failure_threshold"`
}
```

2. Replace `Thresholds` field in `Config` struct:

```go
type Config struct {
	Device         Device   `yaml:"device" json:"device"`
	Ping           Ping     `yaml:"ping" json:"ping"`
	Timings        Timings  `yaml:"timings" json:"timings"`
	Security       Security `yaml:"security" json:"security"`
	ManualOverride bool     `yaml:"manual_override" json:"manual_override"`
	LogLevel       string   `yaml:"log_level" json:"log_level"`
}
```

3. Remove `ScanInterval` from `Timings` (ping interval replaces it):

```go
type Timings struct {
	LockDelay   time.Duration `yaml:"lock_delay" json:"lock_delay"`
	UnlockDelay time.Duration `yaml:"unlock_delay" json:"unlock_delay"`
}
```

4. Update `defaultConfig`:

```go
var defaultConfig = Config{
	Device: Device{MAC: "", Name: ""},
	Ping: Ping{
		Interval:         5 * time.Second,
		Timeout:          2 * time.Second,
		FailureThreshold: 3,
	},
	Timings: Timings{
		LockDelay:   30 * time.Second,
		UnlockDelay: 2 * time.Second,
	},
	Security: Security{
		RequirePIN:      false,
		PIN:             "",
		TrustedNetworks: []string{},
	},
	ManualOverride: false,
	LogLevel:       "info",
}
```

5. Update `Validate()`:

```go
func (c *Config) Validate() error {
	if c.Device.MAC == "" {
		return fmt.Errorf("device MAC address is required")
	}

	if c.Ping.Interval < time.Second {
		return fmt.Errorf("ping interval must be at least 1 second")
	}

	if c.Ping.Timeout < 100*time.Millisecond {
		return fmt.Errorf("ping timeout must be at least 100ms")
	}

	if c.Ping.FailureThreshold < 1 {
		return fmt.Errorf("failure threshold must be at least 1")
	}

	if c.Timings.LockDelay < 0 {
		return fmt.Errorf("lock delay must be non-negative")
	}

	return nil
}
```

6. Update `Save()` to use `Ping` instead of `Thresholds`:

```go
func (c *Config) Save() error {
	viper.Set("device", c.Device)
	viper.Set("ping", c.Ping)
	viper.Set("timings", c.Timings)
	viper.Set("security", c.Security)
	viper.Set("manual_override", c.ManualOverride)
	viper.Set("log_level", c.LogLevel)

	return viper.WriteConfig()
}
```

7. Update `CreateDefaultConfig()` similarly (replace `thresholds` with `ping`).

**Step 4: Update configs/default.yaml**

```yaml
device:
  mac: ""
  name: ""

ping:
  interval: 5s
  timeout: 2s
  failure_threshold: 3

timings:
  lock_delay: 30s
  unlock_delay: 2s

security:
  require_pin: false
  pin: ""
  trusted_networks: []

manual_override: false
log_level: "info"
```

**Step 5: Run tests**

Run: `cd /home/mlu/Documents/project/lockiducky && go test ./internal/config/ -v`

Expected: PASS for all tests.

**Step 6: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go configs/default.yaml
git commit -m "feat: replace RSSI thresholds with ping-based config"
```

---

### Task 4: Rewrite the Bluetooth scanner to use L2CAP ping

**Files:**
- Rewrite: `internal/bluetooth/scanner.go`
- Modify: `internal/bluetooth/device.go`

**Step 1: Simplify device.go**

Replace the RSSI-based `Device` struct. Keep `MAC`, `Name`, `LastSeen`, `IsConnected`. Remove `RSSI`. Add `LastLatency` and `ConsecutiveFailures`:

```go
package bluetooth

import (
	"fmt"
	"strings"
	"time"
)

// Device represents a tracked Bluetooth device.
type Device struct {
	MAC                 string        `json:"mac"`
	Name                string        `json:"name"`
	LastSeen            time.Time     `json:"last_seen"`
	Present             bool          `json:"present"`
	LastLatency         time.Duration `json:"last_latency"`
	ConsecutiveFailures int           `json:"consecutive_failures"`
}

func (d *Device) String() string {
	status := "away"
	if d.Present {
		status = fmt.Sprintf("present (latency: %v)", d.LastLatency.Round(time.Millisecond))
	}
	return fmt.Sprintf("%s (%s) - %s", d.Name, d.MAC, status)
}

func (d *Device) TimeSinceLastSeen() time.Duration {
	return time.Since(d.LastSeen)
}

func ParseMAC(mac string) string {
	mac = strings.ToUpper(mac)
	mac = strings.ReplaceAll(mac, "-", ":")
	return mac
}

func ValidateMAC(mac string) bool {
	normalized := ParseMAC(mac)
	parts := strings.Split(normalized, ":")

	if len(parts) != 6 {
		return false
	}

	for _, part := range parts {
		if len(part) != 2 {
			return false
		}
		for _, char := range part {
			if !((char >= '0' && char <= '9') || (char >= 'A' && char <= 'F')) {
				return false
			}
		}
	}

	return true
}
```

**Step 2: Rewrite scanner.go**

Replace the entire D-Bus/bluetoothctl scanner with a simple ping loop:

```go
package bluetooth

import (
	"context"
	"log"
	"sync"
	"time"
)

// Scanner monitors a Bluetooth device's presence using L2CAP ping.
type Scanner struct {
	pinger     *L2Pinger
	device     *Device
	mu         sync.RWMutex
	isScanning bool
	scanMu     sync.Mutex
	cancelFunc context.CancelFunc
}

// NewScanner creates a Scanner that pings the given MAC address.
func NewScanner(mac string) (*Scanner, error) {
	pinger, err := NewL2Pinger(mac)
	if err != nil {
		return nil, err
	}

	return &Scanner{
		pinger: pinger,
		device: &Device{
			MAC:  ParseMAC(mac),
			Name: "",
		},
	}, nil
}

// SetTarget changes the target MAC address.
func (s *Scanner) SetTarget(mac string) error {
	pinger, err := NewL2Pinger(mac)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pinger = pinger
	s.device = &Device{MAC: ParseMAC(mac)}
	return nil
}

// StartScanning begins periodic L2CAP pings.
func (s *Scanner) StartScanning(ctx context.Context, interval time.Duration, timeout time.Duration) {
	s.scanMu.Lock()
	if s.isScanning {
		s.scanMu.Unlock()
		return
	}
	s.isScanning = true
	s.scanMu.Unlock()

	s.pinger.SetTimeout(timeout)

	scanCtx, cancel := context.WithCancel(ctx)
	s.cancelFunc = cancel

	go func() {
		defer func() {
			s.scanMu.Lock()
			s.isScanning = false
			s.scanMu.Unlock()
		}()

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		// Do an initial ping immediately
		s.doPing()

		for {
			select {
			case <-scanCtx.Done():
				return
			case <-ticker.C:
				s.doPing()
			}
		}
	}()
}

func (s *Scanner) doPing() {
	result := s.pinger.Ping()

	s.mu.Lock()
	defer s.mu.Unlock()

	if result.Success {
		s.device.Present = true
		s.device.LastSeen = time.Now()
		s.device.LastLatency = result.Latency
		s.device.ConsecutiveFailures = 0
	} else {
		s.device.ConsecutiveFailures++
		s.device.Present = false
		if s.device.ConsecutiveFailures == 1 {
			log.Printf("Ping failed: %v", result.Error)
		}
	}
}

// GetTargetDevice returns a copy of the current device state.
func (s *Scanner) GetTargetDevice() *Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copy := *s.device
	return &copy
}

// IsScanning returns whether the scanner is actively running.
func (s *Scanner) IsScanning() bool {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	return s.isScanning
}

// Close stops scanning.
func (s *Scanner) Close() error {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if s.cancelFunc != nil {
		s.cancelFunc()
	}
	s.isScanning = false
	return nil
}
```

**Step 3: Verify it compiles**

Run: `cd /home/mlu/Documents/project/lockiducky && go build ./internal/bluetooth/`

Expected: Compile errors in other packages that reference removed fields. That's expected - we fix those in the next tasks.

**Step 4: Commit**

```bash
git add internal/bluetooth/scanner.go internal/bluetooth/device.go
git commit -m "feat: rewrite scanner to use L2CAP ping instead of RSSI"
```

---

### Task 5: Update the daemon to use ping-based presence logic

**Files:**
- Rewrite: `cmd/daemon.go`

**Step 1: Rewrite daemon.go**

Replace the RSSI threshold logic with consecutive failure counting:

```go
package cmd

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/locker"

	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Run LockiDucky as a background daemon",
	Long: `Start the LockiDucky daemon which continuously pings your phone via
Bluetooth L2CAP echo and automatically locks/unlocks your computer based
on whether the device responds.`,
	Run: runDaemon,
}

func init() {
	rootCmd.AddCommand(daemonCmd)

	daemonCmd.Flags().BoolP("verbose", "v", false, "Enable verbose logging")
	daemonCmd.Flags().Bool("no-lock", false, "Disable actual locking/unlocking (testing mode)")
}

func runDaemon(cmd *cobra.Command, args []string) {
	verbose, _ := cmd.Flags().GetBool("verbose")
	noLock, _ := cmd.Flags().GetBool("no-lock")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	if cfg.Device.MAC == "" {
		log.Fatal("No target device configured. Please run 'lockiducky config' first.")
	}

	if verbose {
		log.Println("Starting LockiDucky daemon...")
		log.Printf("Target device: %s (%s)", cfg.Device.Name, cfg.Device.MAC)
		log.Printf("Ping interval: %v", cfg.Ping.Interval)
		log.Printf("Ping timeout: %v", cfg.Ping.Timeout)
		log.Printf("Failure threshold: %d", cfg.Ping.FailureThreshold)
		log.Printf("Lock delay: %v", cfg.Timings.LockDelay)
		if noLock {
			log.Println("No-lock mode enabled - will not actually lock/unlock")
		}
	}

	scanner, err := bluetooth.NewScanner(cfg.Device.MAC)
	if err != nil {
		log.Fatalf("Failed to create scanner: %v", err)
	}
	defer scanner.Close()

	systemLocker, err := locker.NewSystemLocker()
	if err != nil {
		log.Fatalf("Failed to create system locker: %v", err)
	}

	if verbose {
		log.Printf("Using lock method: %s", systemLocker.GetLockMethod())
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		if verbose {
			log.Println("Received shutdown signal, stopping daemon...")
		}
		cancel()
	}()

	// Start the ping loop
	scanner.StartScanning(ctx, cfg.Ping.Interval, cfg.Ping.Timeout)

	// Main loop: check device state and decide lock/unlock
	ticker := time.NewTicker(cfg.Ping.Interval)
	defer ticker.Stop()

	var (
		lockTimer      *time.Timer
		wasPresent     = false
		manualOverride = cfg.ManualOverride
	)

	for {
		select {
		case <-ctx.Done():
			if verbose {
				log.Println("Daemon stopped")
			}
			return

		case <-ticker.C:
			if manualOverride {
				continue
			}

			device := scanner.GetTargetDevice()

			if verbose {
				if device.Present {
					log.Printf("Device present: %s (latency: %v)",
						device.MAC, device.LastLatency.Round(time.Millisecond))
				} else {
					log.Printf("Device away: %s (consecutive failures: %d)",
						device.MAC, device.ConsecutiveFailures)
				}
			}

			isAway := device.ConsecutiveFailures >= cfg.Ping.FailureThreshold

			if device.Present && !wasPresent {
				// Device came back
				log.Printf("Device returned! Latency: %v", device.LastLatency.Round(time.Millisecond))

				if lockTimer != nil {
					lockTimer.Stop()
					lockTimer = nil
					log.Println("Lock timer cancelled")
				}

				if !noLock {
					locked, err := systemLocker.IsLocked()
					if err == nil && locked {
						time.Sleep(cfg.Timings.UnlockDelay)
						if err := systemLocker.Unlock(); err != nil {
							log.Printf("Unlock failed: %v", err)
						} else {
							log.Println("Screen unlocked")
						}
					}
				}
				wasPresent = true

			} else if isAway && wasPresent {
				// Device just went away
				wasPresent = false

				if lockTimer == nil {
					log.Printf("Device away, starting lock timer (%v)...", cfg.Timings.LockDelay)
					lockTimer = time.AfterFunc(cfg.Timings.LockDelay, func() {
						if !noLock {
							if err := systemLocker.Lock(); err != nil {
								log.Printf("Lock failed: %v", err)
							} else {
								log.Println("Screen locked")
							}
						} else {
							log.Println("Would lock screen (no-lock mode)")
						}
						lockTimer = nil
					})
				}

			} else if device.Present {
				// Still present - prevent screen lock
				if !noLock {
					systemLocker.PreventLock()
				}
			}
		}
	}
}
```

**Step 2: Verify it compiles**

Run: `cd /home/mlu/Documents/project/lockiducky && go build ./cmd/`

Expected: May still fail due to status.go/tui references. Fix those next.

**Step 3: Commit**

```bash
git add cmd/daemon.go
git commit -m "feat: rewrite daemon to use ping-based presence detection"
```

---

### Task 6: Update status command and waybar for ping-based output

**Files:**
- Modify: `cmd/status.go`
- Modify: `internal/waybar/widget.go`

**Step 1: Update status.go**

Replace RSSI fields with presence/latency:

```go
type Status struct {
	Locked              bool   `json:"locked"`
	ManualOverride      bool   `json:"manual_override"`
	DevicePresent       bool   `json:"device_present"`
	Latency             string `json:"latency"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	LastSeen            string `json:"last_seen"`
	Status              string `json:"status"`
}
```

Update `showStatus()` to use `device.Present`, `device.LastLatency`, `device.ConsecutiveFailures` instead of RSSI. Update the human-readable output to show "Present (latency: Xms)" or "Away (failures: N)" instead of RSSI/distance.

Update `determineStatus()` to check `devicePresent` instead of `deviceFound`.

**Step 2: Update waybar/widget.go**

Simplify `GenerateWaybarOutput()` - show present/away status instead of RSSI signal strength. Replace `getRSSIIcon` and `calculateRSSIPercentage` with presence-based display. Class becomes `good` when present, `critical` when away.

**Step 3: Verify compilation**

Run: `cd /home/mlu/Documents/project/lockiducky && go build ./...`

Expected: May still fail due to TUI. Fix next.

**Step 4: Commit**

```bash
git add cmd/status.go internal/waybar/widget.go
git commit -m "feat: update status and waybar for ping-based presence"
```

---

### Task 7: Update TUI for ping-based display

**Files:**
- Modify: `internal/tui/app.go`
- Modify: `internal/tui/styles.go`

**Step 1: Update app.go**

- Remove RSSI-related display from `View()` and `getStatusMessage()`
- Show ping settings instead of RSSI thresholds in status bar
- Device list shows present/away + latency instead of RSSI + distance
- Remove `DiscoverDevices` call (scanner no longer has this method)

**Step 2: Update styles.go**

- Remove `StyleRSSI`, `FormatRSSI`, and RSSI-specific styles (rssiStrongStyle, rssiMediumStyle, rssiWeakStyle)
- These are no longer needed since we don't display RSSI values

**Step 3: Verify full compilation**

Run: `cd /home/mlu/Documents/project/lockiducky && go build ./...`

Expected: PASS - everything compiles.

**Step 4: Commit**

```bash
git add internal/tui/app.go internal/tui/styles.go
git commit -m "feat: update TUI for ping-based presence display"
```

---

### Task 8: Update Makefile and install script for setcap

**Files:**
- Modify: `Makefile`
- Modify: `scripts/install.sh`

**Step 1: Update Makefile install target**

Add `setcap` after copying the binary:

```makefile
install: build
	@echo "Installing $(BINARY_NAME) to $(INSTALL_PATH)..."
	sudo cp $(BUILD_DIR)/$(BINARY_NAME) $(INSTALL_PATH)/
	sudo chmod +x $(INSTALL_PATH)/$(BINARY_NAME)
	sudo setcap cap_net_raw+ep $(INSTALL_PATH)/$(BINARY_NAME)
	@echo "Creating config directory..."
	@mkdir -p $(CONFIG_DIR)
	@if [ ! -f $(CONFIG_DIR)/config.yaml ]; then \
		cp configs/default.yaml $(CONFIG_DIR)/config.yaml; \
		echo "Default configuration installed to $(CONFIG_DIR)/config.yaml"; \
	fi
	@echo "Installation complete"
	@echo ""
	@echo "$(BINARY_NAME) installed with CAP_NET_RAW capability for L2CAP ping."
```

Update the build message to remove the "no special permissions" claim.

**Step 2: Update scripts/install.sh similarly**

Add `setcap` call after binary installation.

**Step 3: Commit**

```bash
git add Makefile scripts/install.sh
git commit -m "build: add setcap cap_net_raw to install for L2CAP ping"
```

---

### Task 9: Remove godbus/dbus dependency and clean up go.mod

**Files:**
- Modify: `go.mod`

**Step 1: Check if dbus is still used anywhere**

Run: `cd /home/mlu/Documents/project/lockiducky && grep -r "godbus/dbus" --include="*.go" .`

The locker package (`internal/locker/linux.go`) may still use D-Bus. If so, keep the dependency. If only the old scanner used it, remove it.

**Step 2: Tidy dependencies**

Run: `cd /home/mlu/Documents/project/lockiducky && go mod tidy`

**Step 3: Verify**

Run: `cd /home/mlu/Documents/project/lockiducky && go build ./... && go test ./...`

Expected: Everything compiles and tests pass.

**Step 4: Commit**

```bash
git add go.mod go.sum
git commit -m "deps: clean up go.mod after scanner rewrite"
```

---

### Task 10: End-to-end test with real device

**Step 1: Build with setcap**

Run:
```bash
cd /home/mlu/Documents/project/lockiducky
make build
sudo setcap cap_net_raw+ep build/lockiducky
```

**Step 2: Configure device**

Ensure `~/.config/lockiducky/config.yaml` has:
```yaml
device:
  mac: "00:00:5E:00:53:01"
  name: "TV00104"
```

**Step 3: Run daemon in test mode**

Run: `./build/lockiducky daemon --verbose --no-lock`

Expected output shows periodic ping results:
```
Device present: 00:00:5E:00:53:01 (latency: 15ms)
```

**Step 4: Test by toggling iPhone Bluetooth off**

Turn off iPhone Bluetooth. After ~15s (3 failures x 5s), should see:
```
Device away, starting lock timer (30s)...
```

Turn Bluetooth back on. Should see:
```
Device returned! Latency: XXms
Lock timer cancelled
```

**Step 5: Final commit**

```bash
git add -A
git commit -m "feat: lockiducky v2 - L2CAP ping-based presence detection

Replace broken RSSI-based Bluetooth scanning with L2CAP echo requests.
iPhones don't emit RSSI on Linux, but L2CAP ping reliably detects presence.
Requires CAP_NET_RAW capability (set during install via setcap)."
```
