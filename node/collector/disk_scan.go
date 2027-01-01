package collector

import (
	"log"
	"sync"
	"time"
)

const (
	scanInterval = 5 * time.Minute
	scanBudget   = 2 * time.Minute
)

// diskScan measures used space by walking files. That is far too slow for
// every report, so it runs in the background and keeps the last result.
type diskScan struct {
	mu      sync.Mutex
	running bool
	at      time.Time
	used    uint64
	ok      bool
}

// latest returns the last finished scan, starting a new one when it is old.
func (s *diskScan) latest(mounts []string) (used uint64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running && time.Since(s.at) >= scanInterval {
		s.running = true
		go s.run(mounts)
	}
	return s.used, s.ok
}

func (s *diskScan) run(mounts []string) {
	used, ok := scanUsed(mounts, time.Now().Add(scanBudget))
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ok && (s.ok || s.at.IsZero()) {
		log.Printf("[disk] could not scan used space within %s, using the filesystem's number", scanBudget)
	}
	s.used, s.ok, s.at, s.running = used, ok, time.Now(), false
}
