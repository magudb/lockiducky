# Bluetooth Setup Guide

LockiDucky uses Bluetooth proximity detection to automatically lock and unlock your computer. With the new **bluetoothctl-based implementation**, no special permissions are required!

## ✨ New Implementation Benefits

- **No root permissions needed** - runs as regular user
- **No Linux capabilities required** - no setcap commands
- **Better compatibility** - works with all modern Linux systems
- **Easier to debug** - uses standard bluetoothctl commands
- **More reliable** - leverages the system Bluetooth stack

## Quick Start

### Installation

```bash
# Install LockiDucky
make install

# Check system requirements
lockiducky check-permissions

# Configure your device
lockiducky config
```

### System Requirements

LockiDucky requires:

1. **bluez package** - Provides bluetoothctl command
2. **Working Bluetooth controller** - Built-in or USB adapter
3. **Paired device** - Your phone/device must be paired

## Package Installation

### Ubuntu/Debian
```bash
sudo apt update
sudo apt install bluez bluez-utils
```

### Arch Linux
```bash
sudo pacman -S bluez bluez-utils
sudo systemctl enable bluetooth
sudo systemctl start bluetooth
```

### Fedora/RHEL/CentOS
```bash
sudo dnf install bluez bluez-tools
sudo systemctl enable bluetooth
sudo systemctl start bluetooth
```

### openSUSE
```bash
sudo zypper install bluez bluez-tools
sudo systemctl enable bluetooth
sudo systemctl start bluetooth
```

## Device Setup

### 1. Pair Your Device

First, pair your iPhone/Android with your computer:

```bash
# Start bluetoothctl
bluetoothctl

# In bluetoothctl:
power on
agent on
discoverable on
scan on

# Wait for your device to appear, then:
pair XX:XX:XX:XX:XX:XX
trust XX:XX:XX:XX:XX:XX
quit
```

### 2. Find Your Device MAC

```bash
# List all paired devices
bluetoothctl devices

# Get detailed info about a device
bluetoothctl info XX:XX:XX:XX:XX:XX
```

### 3. Configure LockiDucky

```bash
# Launch configuration TUI
lockiducky config

# Or edit config manually
nano ~/.config/lockiducky/config.yaml
```

Example configuration:
```yaml
device:
  mac: "00:00:5E:00:53:02"  # Your device's MAC address
  name: "AirPods Pro"       # Human-readable name

thresholds:
  unlock_rssi: -60  # Stronger signal (closer)
  lock_rssi: -80    # Weaker signal (further)
  hysteresis: 5     # Prevent rapid changes

timings:
  scan_interval: 2s
  lock_delay: 30s   # Grace period before locking
  unlock_delay: 2s

security:
  require_pin: false
  trusted_networks: []

manual_override: false
log_level: "info"
```

## How It Works

### Bluetooth Scanning

LockiDucky runs `bluetoothctl` in interactive mode and:

1. **Enables scanning** - `scan on` to detect nearby devices
2. **Clears filters** - `menu scan` → `clear` to get RSSI updates
3. **Monitors RSSI** - Parses `[CHG] Device XX:XX:XX:XX:XX:XX RSSI: -XX` lines
4. **Tracks proximity** - Uses signal strength to determine distance

### Signal Strength (RSSI) Values

RSSI is measured in dBm (decibels relative to milliwatt):

- **-30 to -50 dBm**: Excellent signal (very close)
- **-50 to -60 dBm**: Good signal (close) - **Default unlock threshold**
- **-60 to -70 dBm**: Fair signal (moderate distance)
- **-70 to -80 dBm**: Weak signal (far) - **Default lock threshold**
- **-80 to -90 dBm**: Very weak signal (very far)
- **Below -90 dBm**: No usable signal

### Distance Estimation

Approximate distances (varies by device and environment):

- **-40 dBm**: Touching/pocket (< 1 meter)
- **-50 dBm**: Same room (1-2 meters)
- **-60 dBm**: Nearby (2-5 meters)
- **-70 dBm**: Across room (5-10 meters)
- **-80 dBm**: Different room (10-20 meters)
- **-90 dBm**: Far away (20+ meters)

## Testing Your Setup

### 1. Check System Status

```bash
# Verify system requirements
lockiducky check-permissions

# Check device detection
lockiducky status

# Monitor in real-time
lockiducky status --watch
```

### 2. Test Proximity Detection

```bash
# Run daemon in verbose mode
lockiducky daemon --verbose
```

Walk around with your device and observe RSSI changes:
```
2025/01/01 12:00:01 Device found: AirPods Pro, RSSI: -45 dBm (Very Close)
2025/01/01 12:00:03 Device found: AirPods Pro, RSSI: -65 dBm (Near)
2025/01/01 12:00:05 Device found: AirPods Pro, RSSI: -85 dBm (Far)
```

### 3. Test Lock/Unlock

```bash
# Manual lock test
lockiducky lock

# Manual unlock test
lockiducky unlock

# Toggle manual override
lockiducky override
```

## Troubleshooting

### Common Issues

#### "bluetoothctl not found"
```bash
# Install bluez package (see installation section above)
# Then restart LockiDucky
```

#### "No Bluetooth controller found"
```bash
# Check if Bluetooth hardware exists
lsusb | grep -i bluetooth
rfkill list bluetooth

# Unblock if necessary
sudo rfkill unblock bluetooth

# Start Bluetooth service
sudo systemctl start bluetooth
```

#### "Device not found" or "Stale device"
```bash
# Check if device is paired and trusted
bluetoothctl devices
bluetoothctl info XX:XX:XX:XX:XX:XX

# Re-pair if necessary
bluetoothctl
pair XX:XX:XX:XX:XX:XX
trust XX:XX:XX:XX:XX:XX
```

#### Poor RSSI Detection
```bash
# Check scan filters are cleared
bluetoothctl
menu scan
clear
back
scan on

# Try different scan intervals
lockiducky daemon --scan-interval 1
```

### Debug Mode

Run with verbose logging to see detailed Bluetooth activity:

```bash
# Daemon with full logging
lockiducky daemon --verbose

# Configuration with debug
lockiducky config
```

Example debug output:
```
2025/01/01 12:00:01 Starting Bluetooth scan...
2025/01/01 12:00:02 [CHG] Device 00:00:5E:00:53:02 RSSI: -52
2025/01/01 12:00:03 Target device RSSI updated: -52 dBm
2025/01/01 12:00:04 Smoothed RSSI: -54 dBm (5 samples)
2025/01/01 12:00:05 Signal strong enough to unlock (-54 >= -60)
```

### Performance Optimization

#### Reduce CPU Usage
```yaml
timings:
  scan_interval: 5s  # Longer intervals use less CPU
```

#### Battery Optimization
- Use longer scan intervals when on battery
- Set appropriate lock delays to avoid frequent scanning
- Consider using manual override when working away from device

#### Network Considerations
```yaml
security:
  trusted_networks: ["HomeWiFi", "OfficeNetwork"]  # Only lock/unlock on trusted networks
```

## Security Best Practices

### Network Security
- Only enable on trusted networks
- Use PIN protection for sensitive environments
- Consider manual override for important work

### Device Security
- Keep your paired device secure
- Regularly audit paired devices: `bluetoothctl devices`
- Remove old/unused pairings

### System Security
- Keep bluez package updated
- Monitor system logs for unusual activity
- Use reasonable RSSI thresholds

## Advanced Configuration

### Multiple Devices

You can configure LockiDucky to use any Bluetooth device:

- **AirPods/Headphones** - Most reliable, always with you
- **iPhone/Android** - Good when phone is always nearby
- **Smartwatch** - Excellent choice, rarely removed
- **Fitness tracker** - Good alternative to smartwatch

### Custom Thresholds

Tune RSSI values for your environment:

```yaml
thresholds:
  unlock_rssi: -55  # Closer unlock (more secure)
  lock_rssi: -75    # Closer lock (less secure)
  hysteresis: 10    # More stability, less responsiveness
```

### Timing Adjustments

```yaml
timings:
  scan_interval: 1s   # More responsive (higher CPU)
  lock_delay: 60s     # Longer grace period
  unlock_delay: 1s    # Faster unlocking
```

## Getting Help

### Diagnostic Commands

```bash
# Full system check
lockiducky check-permissions

# Real-time status
lockiducky status --watch

# Test configuration
lockiducky config

# Manual override toggle
lockiducky override
```

### Log Analysis

```bash
# Run daemon with logging
lockiducky daemon --verbose 2>&1 | tee lockiducky.log

# Monitor system Bluetooth
journalctl -u bluetooth -f

# Check for Bluetooth errors
dmesg | grep -i bluetooth
```

### Common Solutions

1. **Restart Bluetooth service**: `sudo systemctl restart bluetooth`
2. **Re-pair device**: Remove and pair again in bluetoothctl
3. **Clear scan filters**: Run `bluetoothctl` → `menu scan` → `clear`
4. **Check device compatibility**: Some devices don't broadcast RSSI regularly
5. **Update bluez**: Newer versions have better device support

### Getting Support

If you need help:

1. Run `lockiducky check-permissions` and share the output
2. Include your config file (remove sensitive data)
3. Provide output from `lockiducky daemon --verbose`
4. Share your Linux distribution and bluez version
5. Describe the specific issue and when it occurs

The bluetoothctl implementation is much more reliable than the previous go-ble version. Most issues are related to device pairing or Bluetooth service configuration rather than LockiDucky itself.