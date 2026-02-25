#!/bin/bash

# LockiDucky Installation Script

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="$HOME/.config/lockiducky"
SERVICE_DIR="$HOME/.config/systemd/user"

print_status() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

check_requirements() {
    print_status "Checking system requirements..."

    # Check if Go is installed (for building from source)
    if ! command -v go &> /dev/null; then
        print_warning "Go not found. Please install Go 1.20+ to build from source."
    fi

    # Check for Bluetooth support
    if ! command -v bluetoothctl &> /dev/null; then
        print_warning "bluetoothctl not found. Bluetooth functionality may not work."
    fi

    # Check for screen locking utilities
    lock_methods=("loginctl" "gnome-screensaver-command" "xdg-screensaver" "i3lock")
    found_lock_method=false

    for method in "${lock_methods[@]}"; do
        if command -v "$method" &> /dev/null; then
            found_lock_method=true
            print_status "Found screen locker: $method"
            break
        fi
    done

    if [ "$found_lock_method" = false ]; then
        print_warning "No supported screen locking method found. Install one of: ${lock_methods[*]}"
    fi
}

build_binary() {
    print_status "Building LockiDucky..."

    if ! command -v go &> /dev/null; then
        print_error "Go is required to build LockiDucky"
        exit 1
    fi

    go build -o lockiducky .
    print_success "Binary built successfully"
}

install_binary() {
    print_status "Installing binary to $INSTALL_DIR..."

    if [ -f "./lockiducky" ]; then
        sudo cp lockiducky "$INSTALL_DIR/"
        sudo chmod +x "$INSTALL_DIR/lockiducky"
        # Grant CAP_NET_RAW so L2CAP ping works without sudo
        sudo setcap cap_net_raw+ep "$INSTALL_DIR/lockiducky"
        print_success "Binary installed with CAP_NET_RAW capability"
    else
        print_error "Binary not found. Please build first."
        exit 1
    fi
}

create_config_dir() {
    print_status "Creating configuration directory..."
    mkdir -p "$CONFIG_DIR"

    # Copy default configuration if it doesn't exist
    if [ ! -f "$CONFIG_DIR/config.yaml" ] && [ -f "./configs/default.yaml" ]; then
        cp ./configs/default.yaml "$CONFIG_DIR/config.yaml"
        print_success "Default configuration created"
    fi
}

install_systemd_service() {
    print_status "Installing systemd user service..."

    mkdir -p "$SERVICE_DIR"

    # Create systemd service file
    cat > "$SERVICE_DIR/lockiducky.service" << EOF
[Unit]
Description=LockiDucky Bluetooth proximity screen locker
After=bluetooth.service

[Service]
Type=simple
ExecStart=$INSTALL_DIR/lockiducky daemon --verbose
Restart=always
RestartSec=5
Environment=HOME=$HOME

[Install]
WantedBy=default.target
EOF

    # Reload systemd and optionally enable service
    systemctl --user daemon-reload
    print_success "Systemd service installed"
    print_status "To enable auto-start: systemctl --user enable lockiducky.service"
    print_status "To start now: systemctl --user start lockiducky.service"
}

install_waybar_scripts() {
    if [ -f "./scripts/waybar-widget.sh" ]; then
        print_status "Installing Waybar widget script..."
        cp ./scripts/waybar-widget.sh "$CONFIG_DIR/"
        chmod +x "$CONFIG_DIR/waybar-widget.sh"
        print_success "Waybar widget script installed to $CONFIG_DIR/waybar-widget.sh"

        print_status "Waybar configuration example:"
        echo '"lockiducky": {'
        echo '    "format": "{}",'
        echo '    "return-type": "json",'
        echo '    "exec": "'$CONFIG_DIR'/waybar-widget.sh",'
        echo '    "interval": 2,'
        echo '    "on-click": "'$CONFIG_DIR'/waybar-widget.sh --click",'
        echo '    "tooltip": true'
        echo '}'
    fi
}

setup_bluetooth_permissions() {
    print_status "Setting up Bluetooth permissions..."

    # Add user to bluetooth group
    if getent group bluetooth > /dev/null 2>&1; then
        sudo usermod -a -G bluetooth "$USER"
        print_success "Added user to bluetooth group"
        print_warning "You may need to log out and back in for group changes to take effect"
    else
        print_warning "bluetooth group not found"
    fi
}

main() {
    print_status "Starting LockiDucky installation..."

    check_requirements

    # Build if source is available
    if [ -f "./go.mod" ]; then
        build_binary
    fi

    # Install binary
    if [ -f "./lockiducky" ]; then
        install_binary
    else
        print_error "No binary found. Please build first or download a pre-compiled binary."
        exit 1
    fi

    create_config_dir
    install_systemd_service
    install_waybar_scripts
    setup_bluetooth_permissions

    print_success "Installation completed!"
    print_status "Next steps:"
    echo "  1. Run 'lockiducky config' to set up your iPhone"
    echo "  2. Start the daemon: 'systemctl --user start lockiducky.service'"
    echo "  3. Enable auto-start: 'systemctl --user enable lockiducky.service'"
    echo "  4. Check status: 'lockiducky status'"
}

# Check if running as root
if [ "$EUID" -eq 0 ]; then
    print_error "Please do not run this installer as root"
    exit 1
fi

main "$@"