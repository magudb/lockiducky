package bluetooth

import (
	"fmt"
	"strings"
	"time"
)

type Device struct {
	MAC         string    `json:"mac"`
	Name        string    `json:"name"`
	RSSI        int       `json:"rssi"`
	LastSeen    time.Time `json:"last_seen"`
	IsConnected bool      `json:"is_connected"`
}

func (d *Device) String() string {
	return fmt.Sprintf("%s (%s) - RSSI: %d dBm", d.Name, d.MAC, d.RSSI)
}

func (d *Device) EstimateDistance() string {
	switch {
	case d.RSSI >= -50:
		return "Very Close (<1m)"
	case d.RSSI >= -60:
		return "Close (1-2m)"
	case d.RSSI >= -70:
		return "Near (2-5m)"
	case d.RSSI >= -80:
		return "Far (5-10m)"
	case d.RSSI >= -90:
		return "Very Far (10-20m)"
	default:
		return "Out of Range (>20m)"
	}
}

func (d *Device) IsInRange(threshold int) bool {
	return d.RSSI >= threshold
}

func (d *Device) TimeSinceLastSeen() time.Duration {
	return time.Since(d.LastSeen)
}

func (d *Device) IsStale(timeout time.Duration) bool {
	return d.TimeSinceLastSeen() > timeout
}

func ParseMAC(mac string) string {
	// Normalize MAC address format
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
