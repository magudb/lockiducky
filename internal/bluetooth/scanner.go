package bluetooth

import (
	"context"
	"log"
	"sync"
	"time"
)

type Scanner struct {
	pinger     *L2Pinger
	device     *Device
	mu         sync.RWMutex
	isScanning bool
	scanMu     sync.Mutex
	cancelFunc context.CancelFunc
}

func NewScanner(mac string) (*Scanner, error) {
	pinger, err := NewL2Pinger(mac)
	if err != nil {
		return nil, err
	}
	return &Scanner{
		pinger: pinger,
		device: &Device{
			MAC: ParseMAC(mac),
		},
	}, nil
}

func (s *Scanner) SetTarget(mac string) error {
	pinger, err := NewL2Pinger(mac)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pinger = pinger
	s.device = &Device{MAC: ParseMAC(mac)}
	return nil
}

func (s *Scanner) StartScanning(ctx context.Context, interval time.Duration, timeout time.Duration) {
	s.scanMu.Lock()
	if s.isScanning {
		s.scanMu.Unlock()
		return
	}
	s.isScanning = true
	s.scanMu.Unlock()

	s.pinger.SetTimeout(timeout)

	scanCtx, cancel := context.WithCancel(ctx)
	s.cancelFunc = cancel

	go func() {
		defer func() {
			s.scanMu.Lock()
			s.isScanning = false
			s.scanMu.Unlock()
		}()

		// Initial ping immediately
		s.doPing()

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-scanCtx.Done():
				return
			case <-ticker.C:
				s.doPing()
			}
		}
	}()
}

func (s *Scanner) doPing() {
	// Take a read lock to safely copy the pinger reference, since SetTarget()
	// can replace s.pinger from another goroutine under a write lock.
	s.mu.RLock()
	pinger := s.pinger
	s.mu.RUnlock()

	result := pinger.Ping()

	s.mu.Lock()
	defer s.mu.Unlock()

	if result.Success {
		s.device.Present = true
		s.device.LastSeen = time.Now()
		s.device.LastLatency = result.Latency
		s.device.ConsecutiveFailures = 0
	} else {
		s.device.ConsecutiveFailures++
		s.device.Present = false
		if s.device.ConsecutiveFailures == 1 {
			log.Printf("Ping failed: %v", result.Error)
		}
	}
}

func (s *Scanner) GetTargetDevice() *Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d := *s.device
	return &d
}

func (s *Scanner) IsScanning() bool {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	return s.isScanning
}

func (s *Scanner) Close() error {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if s.cancelFunc != nil {
		s.cancelFunc()
	}
	s.isScanning = false
	return nil
}
