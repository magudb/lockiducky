// Package config manages LockiDucky configuration loading, validation, and defaults.
//
// Configuration is stored in YAML format at ~/.config/lockiducky/config.yaml
// and includes device settings, RSSI thresholds, timing parameters, and security options.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/viper"
)

type Device struct {
	MAC  string `yaml:"mac" json:"mac"`
	Name string `yaml:"name" json:"name"`
}

type Thresholds struct {
	UnlockRSSI int `yaml:"unlock_rssi" json:"unlock_rssi"`
	LockRSSI   int `yaml:"lock_rssi" json:"lock_rssi"`
	Hysteresis int `yaml:"hysteresis" json:"hysteresis"`
}

type Timings struct {
	ScanInterval time.Duration `yaml:"scan_interval" json:"scan_interval"`
	LockDelay    time.Duration `yaml:"lock_delay" json:"lock_delay"`
	UnlockDelay  time.Duration `yaml:"unlock_delay" json:"unlock_delay"`
}

type Security struct {
	RequirePIN      bool     `yaml:"require_pin" json:"require_pin"`
	PIN             string   `yaml:"pin,omitempty" json:"pin,omitempty"`
	TrustedNetworks []string `yaml:"trusted_networks" json:"trusted_networks"`
}

type Config struct {
	Device         Device     `yaml:"device" json:"device"`
	Thresholds     Thresholds `yaml:"thresholds" json:"thresholds"`
	Timings        Timings    `yaml:"timings" json:"timings"`
	Security       Security   `yaml:"security" json:"security"`
	ManualOverride bool       `yaml:"manual_override" json:"manual_override"`
	LogLevel       string     `yaml:"log_level" json:"log_level"`
}

var defaultConfig = Config{
	Device: Device{
		MAC:  "",
		Name: "",
	},
	Thresholds: Thresholds{
		UnlockRSSI: -60,
		LockRSSI:   -80,
		Hysteresis: 5,
	},
	Timings: Timings{
		ScanInterval: 2 * time.Second,
		LockDelay:    30 * time.Second,
		UnlockDelay:  2 * time.Second,
	},
	Security: Security{
		RequirePIN:      false,
		PIN:             "",
		TrustedNetworks: []string{},
	},
	ManualOverride: false,
	LogLevel:       "info",
}

func Load() (*Config, error) {
	config := defaultConfig

	if err := viper.Unmarshal(&config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &config, nil
}

func (c *Config) Save() error {
	viper.Set("device", c.Device)
	viper.Set("thresholds", c.Thresholds)
	viper.Set("timings", c.Timings)
	viper.Set("security", c.Security)
	viper.Set("manual_override", c.ManualOverride)
	viper.Set("log_level", c.LogLevel)

	return viper.WriteConfig()
}

func (c *Config) Validate() error {
	if c.Device.MAC == "" {
		return fmt.Errorf("device MAC address is required")
	}

	if c.Thresholds.UnlockRSSI <= c.Thresholds.LockRSSI {
		return fmt.Errorf("unlock RSSI threshold must be greater than lock RSSI threshold")
	}

	if c.Thresholds.Hysteresis < 0 {
		return fmt.Errorf("hysteresis must be non-negative")
	}

	if c.Timings.ScanInterval < time.Second {
		return fmt.Errorf("scan interval must be at least 1 second")
	}

	if c.Timings.LockDelay < 0 {
		return fmt.Errorf("lock delay must be non-negative")
	}

	return nil
}

func GetConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	configDir := filepath.Join(home, ".config", "lockiducky")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", err
	}

	return configDir, nil
}

func GetConfigPath() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(configDir, "config.yaml"), nil
}

func CreateDefaultConfig() error {
	configPath, err := GetConfigPath()
	if err != nil {
		return err
	}

	if _, err := os.Stat(configPath); err == nil {
		return nil // Config already exists
	}

	viper.SetConfigFile(configPath)

	// Set default values
	viper.Set("device", defaultConfig.Device)
	viper.Set("thresholds", defaultConfig.Thresholds)
	viper.Set("timings", defaultConfig.Timings)
	viper.Set("security", defaultConfig.Security)
	viper.Set("manual_override", defaultConfig.ManualOverride)
	viper.Set("log_level", defaultConfig.LogLevel)

	return viper.WriteConfig()
}
