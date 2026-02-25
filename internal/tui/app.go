package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

type menuItem int

const (
	deviceManagement menuItem = iota
	viewStatus
	testLock
	testUnlock
	toggleOverride
	saveAndExit
	exitWithoutSaving
)

type Model struct {
	config         *config.Config
	scanner        *bluetooth.Scanner
	devices        []*bluetooth.Device
	selectedDevice int
	selectedMenu   int
	width          int
	height         int
	error          string
	scanning       bool
	message        string

	menuItems []string
}

type tickMsg time.Time
type devicesFoundMsg []*bluetooth.Device
type scanErrorMsg error

func NewModel() (*Model, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	menuItems := []string{
		"📱 Device Management",
		"📊 View Status",
		"🔒 Test Lock",
		"🔓 Test Unlock",
		"✋ Toggle Manual Override",
		"💾 Save & Exit",
		"❌ Exit without Saving",
	}

	return &Model{
		config:       cfg,
		scanner:      nil, // Scanner will be created lazily when needed
		devices:      []*bluetooth.Device{},
		selectedMenu: 0,
		menuItems:    menuItems,
	}, nil
}

func (m Model) Init() tea.Cmd {
	return tickCmd()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			if m.selectedMenu > 0 {
				m.selectedMenu--
			}
		case "down", "j":
			if m.selectedMenu < len(m.menuItems)-1 {
				m.selectedMenu++
			}
		case "enter", " ":
			return m.handleMenuSelection()
		case "s":
			if menuItem(m.selectedMenu) == deviceManagement {
				// Create scanner lazily when needed
				if m.scanner == nil {
					if m.config.Device.MAC == "" {
						m.error = "No device MAC configured. Cannot scan."
						return m, nil
					}
					scanner, err := bluetooth.NewScanner(m.config.Device.MAC)
					if err != nil {
						m.error = fmt.Sprintf("Failed to create scanner: %v", err)
						return m, nil
					}
					m.scanner = scanner
				}
				m.scanning = true
				m.message = "Scanning for devices..."
				m.error = "" // Clear any previous errors
				return m, scanDevicesCmd(m.scanner)
			}
		}

	case tickMsg:
		return m, tickCmd()

	case devicesFoundMsg:
		m.devices = []*bluetooth.Device(msg)
		m.scanning = false
		m.message = fmt.Sprintf("Found %d devices", len(m.devices))

	case scanErrorMsg:
		m.error = fmt.Sprintf("Scan error: %v", msg)
		m.scanning = false
		m.message = ""
	}

	return m, nil
}

func (m Model) handleMenuSelection() (Model, tea.Cmd) {
	switch menuItem(m.selectedMenu) {
	case deviceManagement:
		m.message = "Press 's' to scan for devices, or use ↑/↓ to select a device"
	case viewStatus:
		m.message = m.getStatusMessage()
	case testLock:
		m.message = "🔒 Screen lock test - Feature not implemented in demo"
	case testUnlock:
		m.message = "🔓 Screen unlock test - Feature not implemented in demo"
	case toggleOverride:
		m.config.ManualOverride = !m.config.ManualOverride
		if m.config.ManualOverride {
			m.message = "✋ Manual override enabled"
		} else {
			m.message = "🔄 Manual override disabled"
		}
	case saveAndExit:
		if err := m.config.Save(); err != nil {
			m.error = fmt.Sprintf("Failed to save config: %v", err)
		} else {
			m.message = "Configuration saved!"
			return m, tea.Quit
		}
	case exitWithoutSaving:
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	var content strings.Builder

	// Header
	title := titleStyle.Render("🦆 LockiDucky Configuration")
	content.WriteString(title + "\n\n")

	// Current configuration status
	if m.config.Device.MAC != "" {
		deviceInfo := fmt.Sprintf("📱 Current Device: %s (%s)", m.config.Device.Name, m.config.Device.MAC)
		content.WriteString(containerStyle.Render(deviceInfo) + "\n")
	} else {
		content.WriteString(containerStyle.Render("⚠️  No device configured") + "\n")
	}

	// Status info
	statusInfo := fmt.Sprintf("Manual Override: %t | Lock RSSI: %d | Unlock RSSI: %d",
		m.config.ManualOverride, m.config.Thresholds.LockRSSI, m.config.Thresholds.UnlockRSSI)
	content.WriteString(containerStyle.Render(statusInfo) + "\n\n")

	// Menu
	content.WriteString("Main Menu:\n")
	for i, item := range m.menuItems {
		if i == m.selectedMenu {
			content.WriteString(selectedListItemStyle.Render("▶ "+item) + "\n")
		} else {
			content.WriteString(listItemStyle.Render("  "+item) + "\n")
		}
	}

	// Device management section
	if menuItem(m.selectedMenu) == deviceManagement {
		content.WriteString("\n" + subtitleStyle.Render("Available Devices:") + "\n")
		if m.scanning {
			content.WriteString("🔍 Scanning...\n")
		} else if len(m.devices) == 0 {
			content.WriteString("No devices found. Press 's' to scan.\n")
		} else {
			for i, device := range m.devices {
				deviceText := fmt.Sprintf("%s - RSSI: %d dBm (%s)",
					device.Name, device.RSSI, device.EstimateDistance())
				if i == m.selectedDevice {
					content.WriteString(selectedListItemStyle.Render("▶ "+deviceText) + "\n")
				} else {
					content.WriteString(listItemStyle.Render("  "+deviceText) + "\n")
				}
			}
		}
	}

	// Messages and errors
	content.WriteString("\n")
	if m.error != "" {
		content.WriteString(statusDisconnectedStyle.Render("Error: "+m.error) + "\n")
	}
	if m.message != "" {
		content.WriteString(statusConnectedStyle.Render(m.message) + "\n")
	}

	// Help
	content.WriteString("\n")
	helpText := helpStyle.Render(
		keyStyle.Render("↑/↓") + " navigate • " +
			keyStyle.Render("Enter") + " select • " +
			keyStyle.Render("s") + " scan devices • " +
			keyStyle.Render("q") + " quit")
	content.WriteString(helpText)

	return content.String()
}

func (m Model) getStatusMessage() string {
	if m.config.Device.MAC == "" {
		return "⚠️  No device configured"
	}

	status := fmt.Sprintf("📱 Device: %s (%s)\n", m.config.Device.Name, m.config.Device.MAC)
	status += fmt.Sprintf("🔒 Lock RSSI: %d dBm\n", m.config.Thresholds.LockRSSI)
	status += fmt.Sprintf("🔓 Unlock RSSI: %d dBm\n", m.config.Thresholds.UnlockRSSI)
	status += fmt.Sprintf("⏱️  Lock Delay: %v\n", m.config.Timings.LockDelay)

	if m.config.ManualOverride {
		status += "✋ Manual Override: ACTIVE"
	} else {
		status += "🔄 Manual Override: Disabled"
	}

	return status
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func scanDevicesCmd(scanner *bluetooth.Scanner) tea.Cmd {
	return func() tea.Msg {
		if scanner == nil {
			return scanErrorMsg(fmt.Errorf("scanner not initialized"))
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		devices, err := scanner.DiscoverDevices(ctx, 10*time.Second)
		if err != nil {
			return scanErrorMsg(err)
		}

		return devicesFoundMsg(devices)
	}
}
