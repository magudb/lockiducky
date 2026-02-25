package bluetooth

import (
	"fmt"
	"strings"
	"time"
)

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
