package cmd

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lockiducky/internal/bluetooth"
	"lockiducky/internal/config"
	"lockiducky/internal/locker"

	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Run LockiDucky as a background daemon",
	Long: `Start the LockiDucky daemon which continuously monitors your iPhone's
Bluetooth signal strength and automatically locks/unlocks your computer based
on proximity thresholds.`,
	Run: runDaemon,
}

func init() {
	rootCmd.AddCommand(daemonCmd)

	daemonCmd.Flags().BoolP("verbose", "v", false, "Enable verbose logging")
	daemonCmd.Flags().IntP("scan-interval", "i", 2, "Bluetooth scan interval in seconds")
	daemonCmd.Flags().IntP("lock-delay", "d", 30, "Delay before locking in seconds")
	daemonCmd.Flags().Bool("debug", false, "Enable debug mode (shows all bluetoothctl output)")
	daemonCmd.Flags().Bool("no-lock", false, "Disable actual locking/unlocking (testing mode)")
}

func runDaemon(cmd *cobra.Command, args []string) {
	verbose, _ := cmd.Flags().GetBool("verbose")
	scanInterval, _ := cmd.Flags().GetInt("scan-interval")
	lockDelay, _ := cmd.Flags().GetInt("lock-delay")
	debug, _ := cmd.Flags().GetBool("debug")
	noLock, _ := cmd.Flags().GetBool("no-lock")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	if cfg.Device.MAC == "" {
		log.Fatal("No target device configured. Please run 'lockiducky config' first.")
	}

	if verbose {
		log.Println("Starting LockiDucky daemon...")
		log.Printf("Target device: %s (%s)", cfg.Device.Name, cfg.Device.MAC)
		log.Printf("Scan interval: %d seconds", scanInterval)
		log.Printf("Lock delay: %d seconds", lockDelay)
		log.Printf("Unlock RSSI: %d dBm", cfg.Thresholds.UnlockRSSI)
		log.Printf("Lock RSSI: %d dBm", cfg.Thresholds.LockRSSI)
		if debug {
			log.Println("Debug mode enabled - will show bluetoothctl output")
		}
		if noLock {
			log.Println("No-lock mode enabled - will not actually lock/unlock")
		}
	}

	// Initialize Bluetooth scanner
	scanner, err := bluetooth.NewScanner(cfg.Device.MAC)
	if err != nil {
		log.Fatalf("Failed to create Bluetooth scanner: %v", err)
	}
	defer scanner.Close()

	// Initialize system locker
	systemLocker, err := locker.NewSystemLocker()
	if err != nil {
		log.Fatalf("Failed to create system locker: %v", err)
	}

	if verbose {
		log.Printf("Using lock method: %s", systemLocker.GetLockMethod())
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		if verbose {
			log.Println("Received shutdown signal, stopping daemon...")
		}
		cancel()
	}()

	// Start Bluetooth scanning in background
	go func() {
		err := scanner.StartScanning(ctx, time.Duration(scanInterval)*time.Second)
		if err != nil && err != context.Canceled {
			log.Printf("Scanner error: %v", err)
		}
	}()

	// Main daemon loop
	ticker := time.NewTicker(time.Second * 2) // Check state every 2 seconds
	defer ticker.Stop()

	var (
		manualOverride = cfg.ManualOverride
		lockTimer      *time.Timer
		lastRSSI       = -100
		stableCount    = 0
		preventTicker  = time.NewTicker(30 * time.Second) // Prevent lock every 30 seconds when in range
	)
	defer preventTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			if verbose {
				log.Println("Daemon stopped")
			}
			return

		case <-ticker.C:
			if manualOverride {
				continue // Skip automatic lock/unlock when override is active
			}

			device := scanner.GetTargetDevice()
			currentRSSI := -100 // Default to very weak signal

			if device != nil {
				currentRSSI = device.RSSI
				if verbose {
					staleness := "fresh"
					if device.IsStale(30 * time.Second) {
						staleness = "STALE"
					}
					log.Printf("Device found: %s, RSSI: %d dBm (%s) [%s]",
						device.Name, device.RSSI, device.EstimateDistance(), staleness)
				}
			} else if verbose {
				log.Println("Target device not found - no device object")
			}

			// Apply hysteresis to prevent rapid lock/unlock
			if abs(currentRSSI-lastRSSI) < cfg.Thresholds.Hysteresis {
				stableCount++
			} else {
				if verbose && stableCount > 0 {
					log.Printf("RSSI changed significantly: %d -> %d (resetting stability counter)", lastRSSI, currentRSSI)
				}
				stableCount = 0
			}
			lastRSSI = currentRSSI

			// Only act on stable readings (prevent jitter)
			if stableCount < 3 {
				if verbose && stableCount > 0 {
					log.Printf("Waiting for stable signal (%d/3)", stableCount)
				}
				continue
			}

			currentlyLocked := false
			if !noLock {
				locked, err := systemLocker.IsLocked()
				if err != nil {
					if verbose {
						log.Printf("Error checking lock status: %v", err)
					}
					// Continue without locking functionality if check fails
					continue
				}
				currentlyLocked = locked
				if verbose {
					lockStatus := "unlocked"
					if locked {
						lockStatus = "LOCKED"
					}
					log.Printf("Current lock status: %s", lockStatus)
				}
			}

			// Determine desired state based on RSSI
			shouldUnlock := currentRSSI >= cfg.Thresholds.UnlockRSSI
			shouldLock := currentRSSI < cfg.Thresholds.LockRSSI

			if shouldUnlock && currentlyLocked {
				log.Printf("Strong signal detected (%d dBm >= %d dBm unlock threshold), attempting unlock...",
					currentRSSI, cfg.Thresholds.UnlockRSSI)
				if !noLock {
					if err := systemLocker.Unlock(); err != nil {
						log.Printf("Unlock failed: %v - trying to prevent lock instead", err)
						// Fallback: simulate activity to keep screen awake
						if err := systemLocker.PreventLock(); err != nil {
							log.Printf("PreventLock also failed: %v", err)
						}
					} else {
						log.Println("✓ Screen unlocked successfully")
					}
				}
				if lockTimer != nil {
					lockTimer.Stop()
					lockTimer = nil
				}
			} else if shouldLock && !currentlyLocked {
				if lockTimer == nil {
					log.Printf("Weak signal detected (%d dBm < %d dBm lock threshold), starting lock timer (%d seconds)...",
						currentRSSI, cfg.Thresholds.LockRSSI, lockDelay)
					lockTimer = time.AfterFunc(time.Duration(lockDelay)*time.Second, func() {
						log.Println("Lock timer expired, locking screen...")
						if err := systemLocker.Lock(); err != nil {
							log.Printf("Error locking: %v", err)
						} else {
							log.Println("✓ Screen locked")
						}
						lockTimer = nil
					})
				}
			} else if !shouldLock && lockTimer != nil {
				// Cancel lock timer if signal improved
				log.Printf("Signal improved (%d dBm), canceling lock timer", currentRSSI)
				lockTimer.Stop()
				lockTimer = nil
			}

		case <-preventTicker.C:
			// Periodically prevent lock when device is in range
			if !manualOverride && !noLock {
				device := scanner.GetTargetDevice()
				if device != nil && device.RSSI >= cfg.Thresholds.UnlockRSSI {
					if err := systemLocker.PreventLock(); err != nil {
						if verbose {
							log.Printf("PreventLock periodic check failed: %v", err)
						}
					} else if verbose {
						log.Println("Simulated activity to prevent screen lock")
					}
				}
			}
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
