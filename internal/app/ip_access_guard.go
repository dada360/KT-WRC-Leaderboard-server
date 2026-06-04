package app

import (
	"sync"
	"time"
)

type ipAccessGuard struct {
	mu      sync.Mutex
	entries map[string]ipAccessGuardEntry
	now     func() time.Time
}

type ipAccessGuardEntry struct {
	WindowStarted time.Time
	RequestCount  int
	BlockedUntil  time.Time
}

func newIPAccessGuard() *ipAccessGuard {
	return &ipAccessGuard{
		entries: make(map[string]ipAccessGuardEntry),
		now:     time.Now,
	}
}

func (g *ipAccessGuard) status(ip string) (bool, time.Duration) {
	if g == nil || ip == "" {
		return false, 0
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	entry, ok := g.entries[ip]
	if !ok {
		return false, 0
	}

	now := g.now()
	if !entry.BlockedUntil.IsZero() {
		if now.Before(entry.BlockedUntil) {
			return true, entry.BlockedUntil.Sub(now)
		}
		delete(g.entries, ip)
	}
	return false, 0
}

func (g *ipAccessGuard) recordDenied(ip string) (bool, time.Duration, int, bool) {
	if g == nil || ip == "" {
		return false, 0, 0, false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.now()
	entry := g.entries[ip]
	if !entry.BlockedUntil.IsZero() {
		if now.Before(entry.BlockedUntil) {
			return true, entry.BlockedUntil.Sub(now), entry.RequestCount, false
		}
		entry = ipAccessGuardEntry{}
	}

	if entry.WindowStarted.IsZero() || now.Sub(entry.WindowStarted) >= nonWhitelistObserveWindow {
		entry.WindowStarted = now
		entry.RequestCount = 0
	}

	entry.RequestCount++
	triggered := false
	if entry.RequestCount >= nonWhitelistRequestLimit {
		entry.BlockedUntil = now.Add(nonWhitelistBlockDuration)
		triggered = true
	}
	g.entries[ip] = entry

	if !entry.BlockedUntil.IsZero() {
		return true, entry.BlockedUntil.Sub(now), entry.RequestCount, triggered
	}
	return false, 0, entry.RequestCount, false
}
