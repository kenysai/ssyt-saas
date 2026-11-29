package wecom

import (
	"sync"
	"time"
)

// pushEchoTTL is how long a member this system just wrote is treated as "our own write". WeCom delivers the
// change_contact event within seconds; five minutes covers retries and a slow callback endpoint.
const pushEchoTTL = 5 * time.Minute

// PushEcho remembers the members this system pushed into WeCom, so the change_contact callbacks those writes cause are
// acknowledged without being staged back as inbound review items. Without it every push would leave a pending change
// in the review queue (status, main department and the fields WeCom no longer returns all read as differences).
//
// It lives in the process, which matches the deployment (one backend instance, see README). A restart forgets it; the
// worst case is one echo staged as a review item, which a reviewer rejects.
type PushEcho struct {
	mu  sync.Mutex
	at  map[string]time.Time
	ttl time.Duration
	now func() time.Time
}

func NewPushEcho() *PushEcho {
	return &PushEcho{at: make(map[string]time.Time), ttl: pushEchoTTL, now: time.Now}
}

// Remember records that this system just wrote the member. An empty userid is ignored.
func (p *PushEcho) Remember(userID string) {
	if p == nil || userID == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.at[userID] = now
	// A push is a small batch; dropping expired entries here keeps the map from growing without a janitor.
	for id, at := range p.at {
		if now.Sub(at) > p.ttl {
			delete(p.at, id)
		}
	}
}

// RecentlyPushed reports whether this system wrote the member within the window.
func (p *PushEcho) RecentlyPushed(userID string) bool {
	if p == nil || userID == "" {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	at, ok := p.at[userID]
	return ok && p.now().Sub(at) <= p.ttl
}
