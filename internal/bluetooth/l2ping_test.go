package bluetooth

import (
	"testing"
	"time"
	"unsafe"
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
