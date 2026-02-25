#!/bin/bash

# LockiDucky Waybar Widget Script
# This script provides the Waybar widget integration for LockiDucky

# Configuration
LOCKIDUCKY_CMD="lockiducky"
UPDATE_INTERVAL=2

# Function to check if lockiducky is available
check_lockiducky() {
    if ! command -v "$LOCKIDUCKY_CMD" &> /dev/null; then
        echo '{"text":"❌","alt":"not_installed","tooltip":"LockiDucky not found","class":"error"}'
        return 1
    fi
    return 0
}

# Function to get status
get_status() {
    if check_lockiducky; then
        "$LOCKIDUCKY_CMD" status --waybar 2>/dev/null || echo '{"text":"⚠️","alt":"error","tooltip":"LockiDucky error","class":"error"}'
    fi
}

# Handle click events
handle_click() {
    case "${WAYBAR_BUTTON:-1}" in
        1) # Left click - toggle manual override
            "$LOCKIDUCKY_CMD" override >/dev/null 2>&1
            ;;
        2) # Middle click - refresh
            get_status
            ;;
        3) # Right click - open config
            "$LOCKIDUCKY_CMD" config >/dev/null 2>&1 &
            ;;
    esac
}

# Main execution
if [[ "${1:-}" == "--click" ]]; then
    handle_click
else
    get_status
fi