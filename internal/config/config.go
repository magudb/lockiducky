// Package config manages LockiDucky configuration loading, validation, and defaults.
//
// Configuration is stored in YAML format at ~/.config/lockiducky/config.yaml
// and includes device settings, ping parameters, timing options, and security options.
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

type Ping struct {
	Interval         time.Duration `yaml:"interval" json:"interval"`
	Timeout          time.Duration `yaml:"timeout" json:"timeout"`
	FailureThreshold int           `yaml:"failure_threshold" json:"failure_threshold"`
}

type Timings struct {
	LockDelay   time.Duration `yaml:"lock_delay" json:"lock_delay"`
	UnlockDelay time.Duration `yaml:"unlock_delay" json:"unlock_delay"`
}

type Security struct {
	RequirePIN      bool     `yaml:"require_pin" json:"require_pin"`
	PIN             string   `yaml:"pin,omitempty" json:"pin,omitempty"`
	TrustedNetworks []string `yaml:"trusted_networks" json:"trusted_networks"`
}

type Config struct {
	Device         Device   `yaml:"device" json:"device"`
	Ping           Ping     `yaml:"ping" json:"ping"`
	Timings        Timings  `yaml:"timings" json:"timings"`
	Security       Security `yaml:"security" json:"security"`
	ManualOverride bool     `yaml:"manual_override" json:"manual_override"`
	LogLevel       string   `yaml:"log_level" json:"log_level"`
}

var defaultConfig = Config{
	Device: Device{
		MAC:  "",
		Name: "",
	},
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

func Load() (*Config, error) {
	config := defaultConfig

	if err := viper.Unmarshal(&config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &config, nil
}

func (c *Config) Save() error {
	viper.Set("device", c.Device)
	viper.Set("ping", c.Ping)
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

	if c.Ping.Interval < time.Second {
		return fmt.Errorf("ping interval must be at least 1 second")
	}

	if c.Ping.Timeout < 100*time.Millisecond {
		return fmt.Errorf("ping timeout must be at least 100ms")
	}

	if c.Ping.Timeout >= c.Ping.Interval {
		return fmt.Errorf("ping timeout (%v) must be less than ping interval (%v)", c.Ping.Timeout, c.Ping.Interval)
	}

	if c.Ping.FailureThreshold < 1 {
		return fmt.Errorf("ping failure threshold must be at least 1")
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
	viper.Set("ping", defaultConfig.Ping)
	viper.Set("timings", defaultConfig.Timings)
	viper.Set("security", defaultConfig.Security)
	viper.Set("manual_override", defaultConfig.ManualOverride)
	viper.Set("log_level", defaultConfig.LogLevel)

	return viper.WriteConfig()
}
