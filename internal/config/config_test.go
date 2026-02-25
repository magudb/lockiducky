package config

import (
	"testing"
	"time"
)

func validConfig() Config {
	cfg := defaultConfig
	cfg.Device.MAC = "AA:BB:CC:DD:EE:FF"
	return cfg
}

func TestValidate_RequiresMAC(t *testing.T) {
	cfg := defaultConfig
	cfg.Device.MAC = ""

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty MAC, got nil")
	}
}

func TestValidate_PingDefaults(t *testing.T) {
	cfg := validConfig()

	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected defaults to be valid, got: %v", err)
	}
}

func TestValidate_PingIntervalTooLow(t *testing.T) {
	cfg := validConfig()
	cfg.Ping.Interval = 500 * time.Millisecond

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error for low ping interval, got nil")
	}
	if err.Error() != "ping interval must be at least 1 second" {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestValidate_PingTimeoutTooLow(t *testing.T) {
	cfg := validConfig()
	cfg.Ping.Timeout = 50 * time.Millisecond

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error for low ping timeout, got nil")
	}
	if err.Error() != "ping timeout must be at least 100ms" {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestValidate_TimeoutExceedsInterval(t *testing.T) {
	cfg := validConfig()
	cfg.Ping.Timeout = 5 * time.Second
	cfg.Ping.Interval = 5 * time.Second

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error when timeout >= interval, got nil")
	}
}

func TestValidate_FailureThresholdZero(t *testing.T) {
	cfg := validConfig()
	cfg.Ping.FailureThreshold = 0

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected error for zero failure threshold, got nil")
	}
	if err.Error() != "ping failure threshold must be at least 1" {
		t.Fatalf("unexpected error message: %v", err)
	}
}
