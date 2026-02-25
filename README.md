# 🦆 LockiDucky

RSSI-based computer lock/unlock tool using iPhone proximity detection.

LockiDucky automatically locks and unlocks your computer based on your iPhone's Bluetooth signal strength (RSSI). When you walk away, your computer locks. When you return, it unlocks. Manual override is always available for situations when you forget your phone.

## ✨ Features

- **Automatic Lock/Unlock**: Based on iPhone proximity using Bluetooth RSSI
- **Manual Override**: Always possible to override automatic behavior
- **TUI Configuration**: Beautiful terminal interface built with BubbleTea and Lipgloss
- **Waybar Integration**: Custom widget for status display
- **Cross-Platform**: Supports multiple Linux screen locking methods
- **Configurable Thresholds**: Customize lock/unlock distances
- **Hysteresis**: Prevents rapid lock/unlock cycling
- **Security Features**: PIN protection and trusted network support

## 🚀 Quick Start

### Installation

```bash
# Clone and build
git clone <repository-url>
cd lockiducky
make install
```

**✨ New bluetoothctl implementation** - No special permissions required! See the [Bluetooth Setup Guide](BLUETOOTH_SETUP.md) for details.

### Initial Setup

1. **Configure your iPhone**:
   ```bash
   lockiducky config
   ```

2. **Check system requirements**:
   ```bash
   lockiducky check-permissions
   ```

3. **Test the setup**:
   ```bash
   lockiducky status
   ```

4. **Start the daemon**:
   ```bash
   systemctl --user start lockiducky.service
   systemctl --user enable lockiducky.service
   ```

## 📋 Commands

### Core Commands

- `lockiducky daemon` - Run background service
- `lockiducky config` - Launch TUI configuration
- `lockiducky status` - Show current status
- `lockiducky pair` - Discover and pair devices

### Manual Controls

- `lockiducky lock` - Manually lock screen
- `lockiducky unlock` - Manually unlock with override
- `lockiducky override` - Toggle manual override mode

## ⚙️ Configuration

Configuration is stored in `~/.config/lockiducky/config.yaml`:

```yaml
device:
  mac: "AA:BB:CC:DD:EE:FF"  # Your iPhone's MAC address
  name: "John's iPhone"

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
  pin: ""
  trusted_networks: []

manual_override: false
log_level: "info"
```

## 🎨 Waybar Integration

Add to your Waybar configuration:

```json
{
    "lockiducky": {
        "format": "{}",
        "return-type": "json",
        "exec": "lockiducky status --waybar",
        "interval": 2,
        "on-click": "lockiducky override",
        "on-click-right": "lockiducky config",
        "tooltip": true
    }
}
```

CSS styling available in `~/.config/lockiducky/waybar-widget.sh`.

## 🔧 System Requirements

### Required

- Linux (systemd preferred)
- Bluetooth adapter
- Go 1.20+ (for building)

### Screen Lockers (one of)

- `loginctl` (systemd)
- `gnome-screensaver-command`
- `xdg-screensaver`
- `i3lock`
- `xscreensaver`

### Optional

- Waybar (for widget integration)
- systemd (for service management)

## 🛡️ Security Considerations

- **Programmatic Unlock**: Most screen lockers don't support programmatic unlock for security reasons. LockiDucky works best with systemd's `loginctl`.
- **Manual Override**: Always available as a safety mechanism.
- **PIN Protection**: Optional PIN requirement for manual unlock.
- **Trusted Networks**: Disable locking when connected to trusted WiFi networks.

## 📱 iPhone Setup

1. Ensure Bluetooth is enabled on your iPhone
2. Make your iPhone discoverable (Settings → Bluetooth)
3. Use `lockiducky pair` to find and select your device
4. Note: Your iPhone's MAC address may be randomized; this is normal

## 🐛 Troubleshooting

### Common Issues

**"No target device configured"**
```bash
lockiducky config  # Set up your iPhone
```

**"Device not found"**
- Ensure iPhone Bluetooth is on
- Check if MAC address is correct
- Try re-pairing the device

**"Permission denied" (Bluetooth)**
```bash
sudo usermod -a -G bluetooth $USER  # Add user to bluetooth group
# Log out and back in
```

**Service won't start**
```bash
systemctl --user status lockiducky.service  # Check service status
journalctl --user -u lockiducky.service     # Check logs
```

### Debug Mode

Run with verbose logging:
```bash
lockiducky daemon --verbose
```

## 🤝 Contributing

Contributions welcome! Please read our contributing guidelines and submit pull requests.

## 📄 License

MIT License - see LICENSE file for details.

## 🙏 Acknowledgments

Built with:
- [Cobra](https://github.com/spf13/cobra) - CLI framework
- [BubbleTea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [Lipgloss](https://github.com/charmbracelet/lipgloss) - TUI styling
- [go-ble](https://github.com/go-ble/ble) - Bluetooth Low Energy
- [Viper](https://github.com/spf13/viper) - Configuration management

---

*LockiDucky - Because forgetting to lock your computer shouldn't be a security risk! 🦆*