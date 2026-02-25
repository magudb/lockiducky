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
	Long: `Start the LockiDucky daemon which continuously monitors your phone's
Bluetooth presence via L2CAP ping and automatically locks/unlocks your computer
based on device proximity.`,
	Run: runDaemon,
}

func init() {
	rootCmd.AddCommand(daemonCmd)

	daemonCmd.Flags().BoolP("verbose", "v", false, "Enable verbose logging")
	daemonCmd.Flags().Bool("no-lock", false, "Disable actual locking/unlocking (testing mode)")
}

func runDaemon(cmd *cobra.Command, args []string) {
	verbose, _ := cmd.Flags().GetBool("verbose")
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
		log.Printf("Ping interval: %v", cfg.Ping.Interval)
		log.Printf("Ping timeout: %v", cfg.Ping.Timeout)
		log.Printf("Failure threshold: %d", cfg.Ping.FailureThreshold)
		log.Printf("Lock delay: %v", cfg.Timings.LockDelay)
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
	var systemLocker *locker.SystemLocker
	if !noLock {
		systemLocker, err = locker.NewSystemLocker()
		if err != nil {
			log.Fatalf("Failed to create system locker: %v", err)
		}

		if verbose {
			log.Printf("Using lock method: %s", systemLocker.GetLockMethod())
		}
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
	scanner.StartScanning(ctx, cfg.Ping.Interval, cfg.Ping.Timeout)

	// Main daemon loop
	ticker := time.NewTicker(cfg.Ping.Interval)
	defer ticker.Stop()

	var (
		lockTimer  *time.Timer
		wasPresent = false
		lockDone   = make(chan struct{}, 1) // signals lock timer callback completed
	)

	for {
		select {
		case <-ctx.Done():
			if verbose {
				log.Println("Daemon stopped")
			}
			if lockTimer != nil {
				lockTimer.Stop()
			}
			return

		case <-lockDone:
			// Lock timer callback completed; nil out the timer on the main goroutine
			// to avoid a data race (time.AfterFunc runs on a separate goroutine).
			lockTimer = nil

		case <-ticker.C:
			// Re-read override from config each cycle so `lockiducky override` takes effect
			if liveCfg, err := config.Load(); err == nil && liveCfg.ManualOverride {
				if verbose {
					log.Println("Manual override active - skipping")
				}
				continue
			}

			device := scanner.GetTargetDevice()
			isAway := device.ConsecutiveFailures >= cfg.Ping.FailureThreshold

			if verbose {
				if device.Present {
					log.Printf("Device %s: present (latency: %v)",
						device.Name, device.LastLatency.Round(time.Millisecond))
				} else {
					log.Printf("Device %s: away (consecutive failures: %d/%d)",
						device.Name, device.ConsecutiveFailures, cfg.Ping.FailureThreshold)
				}
			}

			if device.Present && !wasPresent {
				// Device came back
				log.Printf("Device returned - canceling lock timer and unlocking if needed")
				wasPresent = true

				if lockTimer != nil {
					lockTimer.Stop()
					lockTimer = nil
				}

				if !noLock {
					locked, err := systemLocker.IsLocked()
					if err != nil {
						if verbose {
							log.Printf("Error checking lock status: %v", err)
						}
					} else if locked {
						if err := systemLocker.Unlock(); err != nil {
							log.Printf("Unlock failed: %v", err)
						} else {
							log.Println("Screen unlocked - device is back")
						}
					}
				}
			} else if isAway && wasPresent {
				// Device left - start lock grace timer
				log.Printf("Device away (failures: %d) - starting lock timer (%v)",
					device.ConsecutiveFailures, cfg.Timings.LockDelay)
				wasPresent = false

				if lockTimer != nil {
					lockTimer.Stop()
				}

				if !noLock {
					lockTimer = time.AfterFunc(cfg.Timings.LockDelay, func() {
						log.Println("Lock timer expired, locking screen...")
						if err := systemLocker.Lock(); err != nil {
							log.Printf("Error locking: %v", err)
						} else {
							log.Println("Screen locked")
						}
						// Signal main goroutine to nil out lockTimer
						select {
						case lockDone <- struct{}{}:
						default:
						}
					})
				}
			} else if device.Present {
				// Still present - prevent lock
				if !noLock {
					if err := systemLocker.PreventLock(); err != nil {
						if verbose {
							log.Printf("PreventLock failed: %v", err)
						}
					} else if verbose {
						log.Println("Simulated activity to prevent screen lock")
					}
				}
			}
		}
	}
}
