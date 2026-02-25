// Package bluetooth provides Bluetooth device scanning and RSSI monitoring
// using BlueZ D-Bus API and bluetoothctl commands.
//
// The Scanner type monitors nearby Bluetooth devices and tracks their RSSI
// (Received Signal Strength Indicator) values over time. It uses a hybrid
// approach combining D-Bus signals for real-time updates and bluetoothctl
// commands for fallback device information.
package bluetooth

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	// RSSI thresholds and defaults
	defaultWeakSignal    = -100 // Default RSSI when device not found
	veryWeakSignalFilter = -90  // Filter threshold for discovery
	defaultSmoothingSize = 5    // Number of RSSI samples to average

	// Timing constants
	rssiUpdateInterval   = 5 * time.Second        // How often to poll device info
	deviceStaleThreshold = 60 * time.Second       // When to consider device data stale
	connectionTimeout    = 3 * time.Second        // Timeout for BT connection attempts
	connectionSettle     = 300 * time.Millisecond // Time to wait after connecting
	bluetoothCtlDelay    = 100 * time.Millisecond // Delay between bluetoothctl commands
)

type Scanner struct {
	targetMAC       string
	devices         map[string]*Device
	devicesMutex    sync.RWMutex
	lastRSSI        []int
	smoothingWindow int
	isScanning      bool
	scanMutex       sync.Mutex
	scanCancel      context.CancelFunc
	lastInfoCheck   time.Time
	infoCheckMutex  sync.Mutex
}

func NewScanner(targetMAC string) (*Scanner, error) {
	// Check if bluetoothctl is available
	if _, err := exec.LookPath("bluetoothctl"); err != nil {
		return nil, fmt.Errorf("bluetoothctl not found: %w\nPlease install bluez package", err)
	}

	return &Scanner{
		targetMAC:       ParseMAC(targetMAC),
		devices:         make(map[string]*Device),
		smoothingWindow: defaultSmoothingSize,
		lastRSSI:        make([]int, 0, defaultSmoothingSize),
	}, nil
}

func (s *Scanner) SetTarget(mac string) {
	s.devicesMutex.Lock()
	defer s.devicesMutex.Unlock()
	s.targetMAC = ParseMAC(mac)
}

func (s *Scanner) GetTarget() string {
	s.devicesMutex.RLock()
	defer s.devicesMutex.RUnlock()
	return s.targetMAC
}

func (s *Scanner) StartScanning(ctx context.Context, interval time.Duration) error {
	s.scanMutex.Lock()
	if s.isScanning {
		s.scanMutex.Unlock()
		return fmt.Errorf("scanner is already running")
	}
	s.isScanning = true
	s.scanMutex.Unlock()

	// Connect to system D-Bus
	conn, err := dbus.SystemBus()
	if err != nil {
		s.isScanning = false
		return fmt.Errorf("failed to connect to system bus: %w", err)
	}

	scanCtx, cancel := context.WithCancel(ctx)
	s.scanCancel = cancel

	// Start discovery on the Bluetooth adapter
	adapter := conn.Object("org.bluez", dbus.ObjectPath("/org/bluez/hci0"))
	err = adapter.Call("org.bluez.Adapter1.StartDiscovery", 0).Err
	if err != nil {
		log.Printf("Warning: Failed to start discovery: %v (may already be running)", err)
	}

	// Subscribe to D-Bus signals for PropertiesChanged
	err = conn.AddMatchSignal(
		dbus.WithMatchObjectPath("/org/bluez/hci0"),
		dbus.WithMatchInterface("org.freedesktop.DBus.Properties"),
		dbus.WithMatchMember("PropertiesChanged"),
	)
	if err != nil {
		cancel()
		s.isScanning = false
		return fmt.Errorf("failed to add match signal: %w", err)
	}

	signals := make(chan *dbus.Signal, 10)
	conn.Signal(signals)

	// Monitor D-Bus signals for RSSI updates
	go func() {
		defer func() {
			s.scanMutex.Lock()
			s.isScanning = false
			s.scanMutex.Unlock()
			conn.RemoveSignal(signals)
			close(signals)
			// Stop discovery
			adapter.Call("org.bluez.Adapter1.StopDiscovery", 0)
		}()

		ticker := time.NewTicker(rssiUpdateInterval)
		defer ticker.Stop()

		for {
			select {
			case <-scanCtx.Done():
				return
			case <-ticker.C:
				// Periodically update device info via bluetoothctl
				if s.targetMAC != "" {
					s.updateDeviceFromInfo()
				}
			case signal := <-signals:
				if signal == nil {
					continue
				}

				// Parse PropertiesChanged signals
				if signal.Name == "org.freedesktop.DBus.Properties.PropertiesChanged" {
					if len(signal.Body) < 2 {
						continue
					}

					iface, ok := signal.Body[0].(string)
					if !ok || iface != "org.bluez.Device1" {
						continue
					}

					changed, ok := signal.Body[1].(map[string]dbus.Variant)
					if !ok {
						continue
					}

					// Extract device path to get MAC address
					devicePath := string(signal.Path)
					if !strings.HasPrefix(devicePath, "/org/bluez/hci0/dev_") {
						continue
					}

					macStr := strings.TrimPrefix(devicePath, "/org/bluez/hci0/dev_")
					macStr = strings.ReplaceAll(macStr, "_", ":")
					mac := ParseMAC(macStr)

					s.devicesMutex.Lock()
					device, exists := s.devices[mac]
					if !exists {
						device = &Device{
							MAC:      mac,
							Name:     "Unknown Device",
							RSSI:     defaultWeakSignal,
							LastSeen: time.Now(),
						}
						s.devices[mac] = device
					}

					// Update device properties
					updated := false
					if rssiVal, ok := changed["RSSI"]; ok {
						if rssi, ok := rssiVal.Value().(int16); ok {
							device.RSSI = int(rssi)
							device.LastSeen = time.Now()
							updated = true

							// Update RSSI smoothing for target device
							if mac == s.targetMAC {
								s.updateRSSISmoothing(int(rssi))
								log.Printf("RSSI update for target device %s: %d dBm", mac, rssi)
							}
						}
					}

					if nameVal, ok := changed["Name"]; ok {
						if name, ok := nameVal.Value().(string); ok && name != "" {
							device.Name = name
							updated = true
						}
					}

					if connVal, ok := changed["Connected"]; ok {
						if connected, ok := connVal.Value().(bool); ok {
							device.IsConnected = connected
							updated = true
						}
					}

					if updated {
						device.LastSeen = time.Now()
					}

					s.devicesMutex.Unlock()
				}
			}
		}
	}()

	// Wait for context cancellation
	<-scanCtx.Done()

	return ctx.Err()
}

func (s *Scanner) StopScanning() error {
	s.scanMutex.Lock()
	defer s.scanMutex.Unlock()

	if !s.isScanning {
		return nil
	}

	if s.scanCancel != nil {
		s.scanCancel()
	}

	s.isScanning = false
	return nil
}

func (s *Scanner) updateRSSISmoothing(rssi int) {
	if len(s.lastRSSI) >= s.smoothingWindow {
		s.lastRSSI = s.lastRSSI[1:]
	}
	s.lastRSSI = append(s.lastRSSI, rssi)
}

func (s *Scanner) GetSmoothedRSSI() int {
	if len(s.lastRSSI) == 0 {
		return defaultWeakSignal
	}

	sum := 0
	for _, rssi := range s.lastRSSI {
		sum += rssi
	}
	return sum / len(s.lastRSSI)
}

// GetRSSIViaConnection attempts to get RSSI by connecting to the device briefly
func (s *Scanner) GetRSSIViaConnection(mac string) (int, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return defaultWeakSignal, fmt.Errorf("failed to connect to system bus: %w", err)
	}

	// Convert MAC to D-Bus path format
	dbusPath := "/org/bluez/hci0/dev_" + strings.ReplaceAll(mac, ":", "_")
	device := conn.Object("org.bluez", dbus.ObjectPath(dbusPath))

	// Check if already connected
	var connected bool
	err = device.Call("org.freedesktop.DBus.Properties.Get", 0, "org.bluez.Device1", "Connected").Store(&connected)
	wasConnected := err == nil && connected

	// If not connected, try to connect briefly with timeout
	if !wasConnected {
		connectErr := make(chan error, 1)
		go func() {
			connectErr <- device.Call("org.bluez.Device1.Connect", 0).Err
		}()

		select {
		case err := <-connectErr:
			if err != nil {
				// Don't spam logs for expected connection failures
				return defaultWeakSignal, fmt.Errorf("connection timeout or failed")
			}
		case <-time.After(connectionTimeout):
			return defaultWeakSignal, fmt.Errorf("connection timeout")
		}

		// Give it a moment to establish connection
		time.Sleep(connectionSettle)
	}

	// Try to get RSSI
	var rssi int16
	err = device.Call("org.freedesktop.DBus.Properties.Get", 0, "org.bluez.Device1", "RSSI").Store(&rssi)

	// If we connected, disconnect
	if !wasConnected {
		device.Call("org.bluez.Device1.Disconnect", 0)
	}

	if err != nil {
		return defaultWeakSignal, fmt.Errorf("RSSI not available")
	}

	return int(rssi), nil
}

func (s *Scanner) GetTargetDevice() *Device {
	s.devicesMutex.RLock()
	device, exists := s.devices[s.targetMAC]
	s.devicesMutex.RUnlock()

	// If device doesn't exist or is very stale, try to update it with info command
	if !exists || (device != nil && time.Since(device.LastSeen) > deviceStaleThreshold) {
		s.updateDeviceFromInfo()

		// Try again after update
		s.devicesMutex.RLock()
		device, exists = s.devices[s.targetMAC]
		s.devicesMutex.RUnlock()
	}

	if !exists {
		return nil
	}

	// Return a copy to avoid race conditions
	deviceCopy := *device
	return &deviceCopy
}

func (s *Scanner) updateDeviceFromInfo() {
	s.infoCheckMutex.Lock()
	defer s.infoCheckMutex.Unlock()

	// Rate limit info checks to once every 5 seconds
	if time.Since(s.lastInfoCheck) < rssiUpdateInterval {
		return
	}
	s.lastInfoCheck = time.Now()

	// Get device info via bluetoothctl info command
	cmd := exec.Command("bluetoothctl", "info", s.targetMAC)
	output, err := cmd.Output()
	if err != nil {
		return // Device not available
	}

	lines := strings.Split(string(output), "\n")
	var name, connected string
	var rssi int = defaultWeakSignal
	rssiFound := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if value, found := strings.CutPrefix(line, "Name: "); found {
			name = value
		} else if value, found := strings.CutPrefix(line, "Connected: "); found {
			connected = value
		} else if rssiStr, found := strings.CutPrefix(line, "RSSI: "); found {
			if parsed, err := strconv.Atoi(rssiStr); err == nil {
				rssi = parsed
				rssiFound = true
			}
		}
	}

	// If we didn't get RSSI from bluetoothctl info, try connecting to get it
	if !rssiFound {
		if connRSSI, err := s.GetRSSIViaConnection(s.targetMAC); err == nil {
			rssi = connRSSI
			rssiFound = true
			log.Printf("Got RSSI via connection: %d dBm", rssi)
		}
		// Don't log connection failures - they're expected when device is out of range
	}

	// Only update if we got useful information
	if name != "" {
		s.devicesMutex.Lock()

		// Check if device exists, create or update it
		if device, exists := s.devices[s.targetMAC]; exists {
			device.Name = name
			device.LastSeen = time.Now()
			device.IsConnected = (connected == "yes")
			// Only update RSSI if we got a valid reading
			if rssiFound && rssi > defaultWeakSignal {
				device.RSSI = rssi
				if s.targetMAC == ParseMAC(s.targetMAC) {
					s.updateRSSISmoothing(rssi)
				}
			}
		} else {
			// Create new device entry
			s.devices[s.targetMAC] = &Device{
				MAC:         s.targetMAC,
				Name:        name,
				RSSI:        rssi,
				LastSeen:    time.Now(),
				IsConnected: (connected == "yes"),
			}
		}

		s.devicesMutex.Unlock()
	}
}

func (s *Scanner) GetAllDevices() []*Device {
	s.devicesMutex.RLock()
	defer s.devicesMutex.RUnlock()

	devices := make([]*Device, 0, len(s.devices))
	for _, device := range s.devices {
		deviceCopy := *device
		devices = append(devices, &deviceCopy)
	}

	return devices
}

func (s *Scanner) DiscoverDevices(ctx context.Context, timeout time.Duration) ([]*Device, error) {
	discoveryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Run a one-time scan for device discovery
	cmd := exec.CommandContext(discoveryCtx, "bluetoothctl")

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start bluetoothctl: %w", err)
	}

	devices := make(map[string]*Device)
	var devicesMutex sync.RWMutex

	// Configure and start scan
	go func() {
		defer stdin.Close()
		fmt.Fprintln(stdin, "menu scan")
		time.Sleep(bluetoothCtlDelay)
		fmt.Fprintln(stdin, "clear")
		time.Sleep(bluetoothCtlDelay)
		fmt.Fprintln(stdin, "back")
		time.Sleep(bluetoothCtlDelay)
		fmt.Fprintln(stdin, "scan on")

		<-discoveryCtx.Done()
		fmt.Fprintln(stdin, "scan off")
		fmt.Fprintln(stdin, "quit")
	}()

	// Parse output
	go func() {
		scanner := bufio.NewScanner(stdout)
		rssiRegex := regexp.MustCompile(`\[CHG\] Device ([A-Fa-f0-9:]{17}) RSSI: (-?\d+)`)
		deviceRegex := regexp.MustCompile(`\[(?:NEW|CHG)\] Device ([A-Fa-f0-9:]{17})(?: (.+))?`)

		for scanner.Scan() {
			select {
			case <-discoveryCtx.Done():
				return
			default:
			}

			line := scanner.Text()

			// Parse RSSI updates
			if matches := rssiRegex.FindStringSubmatch(line); matches != nil {
				mac := ParseMAC(matches[1])
				rssi, err := strconv.Atoi(matches[2])
				if err != nil {
					continue
				}

				// Filter out very weak signals during discovery
				if rssi < veryWeakSignalFilter {
					continue
				}

				devicesMutex.Lock()
				if device, exists := devices[mac]; exists {
					device.RSSI = rssi
					device.LastSeen = time.Now()
				} else {
					devices[mac] = &Device{
						MAC:         mac,
						Name:        "Unknown Device",
						RSSI:        rssi,
						LastSeen:    time.Now(),
						IsConnected: false,
					}
				}
				devicesMutex.Unlock()
			}

			// Parse device discoveries
			if matches := deviceRegex.FindStringSubmatch(line); matches != nil {
				mac := ParseMAC(matches[1])
				var name string
				if len(matches) > 2 && matches[2] != "" {
					name = strings.TrimSpace(matches[2])
				} else {
					name = "Unknown Device"
				}

				devicesMutex.Lock()
				if device, exists := devices[mac]; exists {
					if name != "Unknown Device" && name != "" {
						device.Name = name
					}
				} else {
					devices[mac] = &Device{
						MAC:         mac,
						Name:        name,
						RSSI:        defaultWeakSignal,
						LastSeen:    time.Now(),
						IsConnected: false,
					}
				}
				devicesMutex.Unlock()
			}
		}
	}()

	// Wait for completion
	cmd.Wait()

	result := make([]*Device, 0, len(devices))
	for _, device := range devices {
		result = append(result, device)
	}

	return result, nil
}

func (s *Scanner) IsTargetInRange(threshold int) bool {
	device := s.GetTargetDevice()
	if device == nil {
		return false
	}

	// Use smoothed RSSI for more stable results
	smoothedRSSI := s.GetSmoothedRSSI()
	return smoothedRSSI >= threshold
}

func (s *Scanner) IsScanning() bool {
	s.scanMutex.Lock()
	defer s.scanMutex.Unlock()
	return s.isScanning
}

func (s *Scanner) Close() error {
	return s.StopScanning()
}
