// Package cmd provides command-line interface for LockiDucky
package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var checkCmd = &cobra.Command{
	Use:   "check-permissions",
	Short: "Check if LockiDucky can access Bluetooth functionality",
	Long: `Verify that LockiDucky has the necessary system requirements for
Bluetooth proximity detection. This command checks for:

- bluetoothctl availability (from bluez package)
- Bluetooth controller presence and status
- Basic system requirements

No special permissions are required with the bluetoothctl implementation.`,
	Run: runCheck,
}

func init() {
	rootCmd.AddCommand(checkCmd)
}

func runCheck(_ *cobra.Command, _ []string) {
	fmt.Println("🔍 LockiDucky System Check")
	fmt.Println("=" + strings.Repeat("=", 25))

	allGood := true
	var bluetoothctlOK bool
	var binaryPath string

	// Check 1: Check bluetoothctl availability
	fmt.Print("\n1. Checking bluetoothctl... ")
	bluetoothctlMsg := ""
	bluetoothctlOK, bluetoothctlMsg = checkBluetoothctl()
	if bluetoothctlOK {
		fmt.Printf("✅ Available\n   %s\n", bluetoothctlMsg)
	} else {
		fmt.Printf("❌ Missing\n   %s\n", bluetoothctlMsg)
		allGood = false
	}

	// Check 2: Check Bluetooth controller
	fmt.Print("2. Checking Bluetooth controller... ")
	bluetoothOK, bluetoothMsg := checkBluetooth()
	if bluetoothOK {
		fmt.Printf("✅ Available\n   %s\n", bluetoothMsg)
	} else {
		fmt.Printf("⚠️  Issues detected\n   %s\n", bluetoothMsg)
		allGood = false
	}

	// Check 3: Find the binary path
	fmt.Print("3. Finding LockiDucky binary... ")
	var err error
	binaryPath, err = findLockiducky()
	if err != nil {
		fmt.Printf("❌ Failed\n   Error: %v\n", err)
		allGood = false
	} else {
		fmt.Printf("✅ Found at %s\n", binaryPath)
	}

	// Summary and recommendations
	fmt.Println("\n" + strings.Repeat("=", 40))
	if allGood {
		fmt.Println("🎉 All checks passed! LockiDucky should work correctly.")
		fmt.Println("\n✨ New bluetoothctl implementation - no special permissions needed!")
		fmt.Println("\nYou can now run:")
		fmt.Println("  lockiducky daemon --verbose")
		fmt.Println("  lockiducky status")
	} else {
		fmt.Println("⚠️  Some issues were found. Here's how to fix them:")

		if !bluetoothctlOK {
			fmt.Println("\n📝 bluetoothctl missing:")
			fmt.Println("   Ubuntu/Debian: sudo apt install bluez")
			fmt.Println("   Arch Linux: sudo pacman -S bluez bluez-utils")
			fmt.Println("   Fedora/RHEL: sudo dnf install bluez")
		}

		if binaryPath == "" {
			fmt.Println("\n📝 Binary not found:")
			fmt.Println("   Run: make install")
		}

		fmt.Println("\n📚 For detailed help, see: BLUETOOTH_SETUP.md")
	}

	fmt.Println("\n💡 Test your setup with: lockiducky status")
}

func findLockiducky() (string, error) {
	// Check common locations
	locations := []string{
		"/usr/local/bin/lockiducky",
		"./build/lockiducky",
		"./lockiducky",
	}

	// First try the PATH
	if path, err := exec.LookPath("lockiducky"); err == nil {
		return path, nil
	}

	// Then check specific locations
	for _, location := range locations {
		if absPath, err := filepath.Abs(location); err == nil {
			if _, err := os.Stat(absPath); err == nil {
				return absPath, nil
			}
		}
	}

	return "", fmt.Errorf("lockiducky binary not found in common locations")
}

func checkBluetoothctl() (bool, string) {
	if _, err := exec.LookPath("bluetoothctl"); err != nil {
		return false, "bluetoothctl command not found (install bluez package)"
	}

	// Try to get version
	cmd := exec.Command("bluetoothctl", "--version")
	if output, err := cmd.Output(); err == nil {
		version := strings.TrimSpace(string(output))
		return true, fmt.Sprintf("Version: %s", version)
	}

	return true, "Command found"
}

func checkBluetooth() (bool, string) {
	messages := []string{}
	allGood := true

	// Check if bluetoothctl is available
	if _, err := exec.LookPath("bluetoothctl"); err != nil {
		messages = append(messages, "bluetoothctl not found (install bluez package)")
		allGood = false
	} else {
		// Try to get bluetooth controller info
		cmd := exec.Command("bluetoothctl", "show")
		if output, err := cmd.Output(); err != nil {
			messages = append(messages, "Bluetooth controller not accessible")
			allGood = false
		} else {
			outputStr := string(output)
			if strings.Contains(outputStr, "Controller") {
				// Extract controller name
				lines := strings.Split(outputStr, "\n")
				if len(lines) > 0 && strings.Contains(lines[0], "Controller") {
					controller := strings.TrimSpace(strings.Split(lines[0], " ")[1])
					messages = append(messages, fmt.Sprintf("Controller found: %s", controller))
				}
			} else {
				messages = append(messages, "No Bluetooth controller found")
				allGood = false
			}
		}
	}

	// Check rfkill status
	if _, err := exec.LookPath("rfkill"); err == nil {
		cmd := exec.Command("rfkill", "list", "bluetooth")
		if output, err := cmd.Output(); err == nil {
			outputStr := string(output)
			if strings.Contains(outputStr, "Soft blocked: yes") {
				messages = append(messages, "Bluetooth is software blocked (run: rfkill unblock bluetooth)")
				allGood = false
			} else if strings.Contains(outputStr, "Hard blocked: yes") {
				messages = append(messages, "Bluetooth is hardware blocked (check hardware switch)")
				allGood = false
			}
		}
	}

	return allGood, strings.Join(messages, "; ")
}
