package bluetooth

import (
	"testing"
	"time"
)

func TestParseMACToBytes(t *testing.T) {
	tests := []struct {
		name    string
		mac     string
		want    [6]byte
		wantErr bool
	}{
		{
			name: "valid uppercase MAC",
			mac:  "00:00:5E:00:53:01",
			want: [6]byte{0x90, 0xEC, 0xEA, 0xBE, 0x41, 0xB2},
		},
		{
			name: "valid lowercase MAC",
			mac:  "aa:bb:cc:dd:ee:ff",
			want: [6]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF},
		},
		{
			name:    "invalid non-MAC string",
			mac:     "invalid",
			wantErr: true,
		},
		{
			name:    "too few octets",
			mac:     "00:11:22:33:44",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseMACToBytes(tt.mac)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseMACToBytes(%q) expected error, got nil", tt.mac)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseMACToBytes(%q) unexpected error: %v", tt.mac, err)
			}
			if got != tt.want {
				t.Errorf("parseMACToBytes(%q) = %v, want %v", tt.mac, got, tt.want)
			}
		})
	}
}

func TestL2Pinger_InvalidMAC(t *testing.T) {
	invalidMACs := []string{
		"invalid",
		"00:11:22:33:44",
		"",
		"ZZ:ZZ:ZZ:ZZ:ZZ:ZZ",
		"00:11:22:33:44:55:66",
	}

	for _, mac := range invalidMACs {
		t.Run(mac, func(t *testing.T) {
			pinger, err := NewL2Pinger(mac)
			if err == nil {
				t.Errorf("NewL2Pinger(%q) expected error, got pinger: %+v", mac, pinger)
			}
			if pinger != nil {
				t.Errorf("NewL2Pinger(%q) expected nil pinger on error", mac)
			}
		})
	}
}

func TestL2Pinger_ValidMAC(t *testing.T) {
	tests := []struct {
		name     string
		mac      string
		wantMAC  string
		wantAddr [6]byte
	}{
		{
			name:     "uppercase MAC",
			mac:      "00:00:5E:00:53:01",
			wantMAC:  "00:00:5E:00:53:01",
			wantAddr: [6]byte{0x90, 0xEC, 0xEA, 0xBE, 0x41, 0xB2},
		},
		{
			name:     "lowercase MAC normalized to uppercase",
			mac:      "aa:bb:cc:dd:ee:ff",
			wantMAC:  "AA:BB:CC:DD:EE:FF",
			wantAddr: [6]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF},
		},
		{
			name:     "dash-separated MAC normalized",
			mac:      "11-22-33-44-55-66",
			wantMAC:  "11:22:33:44:55:66",
			wantAddr: [6]byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pinger, err := NewL2Pinger(tt.mac)
			if err != nil {
				t.Fatalf("NewL2Pinger(%q) unexpected error: %v", tt.mac, err)
			}
			if pinger.mac != tt.wantMAC {
				t.Errorf("pinger.mac = %q, want %q", pinger.mac, tt.wantMAC)
			}
			if pinger.addr != tt.wantAddr {
				t.Errorf("pinger.addr = %v, want %v", pinger.addr, tt.wantAddr)
			}
			if pinger.timeout != defaultTimeout {
				t.Errorf("pinger.timeout = %v, want %v", pinger.timeout, defaultTimeout)
			}
		})
	}
}

func TestL2Pinger_SetTimeout(t *testing.T) {
	pinger, err := NewL2Pinger("AA:BB:CC:DD:EE:FF")
	if err != nil {
		t.Fatalf("NewL2Pinger failed: %v", err)
	}

	if pinger.timeout != 2*time.Second {
		t.Errorf("default timeout = %v, want 2s", pinger.timeout)
	}

	pinger.SetTimeout(5 * time.Second)
	if pinger.timeout != 5*time.Second {
		t.Errorf("after SetTimeout(5s), timeout = %v, want 5s", pinger.timeout)
	}
}
