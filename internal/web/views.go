package web

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

const (
	viewerCookieName = "wolves_vid"
	viewWindow       = 30 * time.Minute
	// ponytail: single-instance in-memory view deduplication table capped at 16384 entries with lazy expiry and oldest eviction.
	viewTrackerMaxEntries = 16384
)

type viewTracker struct {
	now    func() time.Time
	mu     sync.Mutex
	seenAt map[string]time.Time
}

func newViewTracker(nowFn func() time.Time) *viewTracker {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &viewTracker{
		now:    nowFn,
		seenAt: make(map[string]time.Time),
	}
}

// ShouldCount returns true once per (viewerID, postID) inside the 30-minute window.
func (v *viewTracker) ShouldCount(viewerID string, postID int64) bool {
	if viewerID == "" || postID <= 0 {
		return false
	}
	now := v.now().UTC()
	cutoff := now.Add(-viewWindow)
	key := fmt.Sprintf("%s:%d", viewerID, postID)

	v.mu.Lock()
	defer v.mu.Unlock()

	if prev, ok := v.seenAt[key]; ok && prev.After(cutoff) {
		return false
	}
	if len(v.seenAt) >= viewTrackerMaxEntries {
		v.pruneLocked(cutoff)
	}
	v.seenAt[key] = now
	return true
}

func (v *viewTracker) pruneLocked(cutoff time.Time) {
	for k, ts := range v.seenAt {
		if !ts.After(cutoff) {
			delete(v.seenAt, k)
		}
	}
	if len(v.seenAt) < viewTrackerMaxEntries {
		return
	}
	var oldestKey string
	var oldest time.Time
	first := true
	for k, ts := range v.seenAt {
		if first || ts.Before(oldest) {
			oldestKey = k
			oldest = ts
			first = false
		}
	}
	if oldestKey != "" {
		delete(v.seenAt, oldestKey)
	}
}

func newViewerID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
