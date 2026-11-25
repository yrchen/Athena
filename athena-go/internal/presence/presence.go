package presence

import (
	"context"
	"sort"
	"sync"
	"time"

	"athena-go/internal/identity"
)

type session struct {
	principal identity.Principal
	expires   time.Time
	epoch     uint64
}

// Tracker keeps process-local authenticated session lifetimes.
type Tracker struct {
	mu       sync.Mutex
	next     uint64
	sessions map[uint64]session
}

func New() *Tracker { return &Tracker{sessions: make(map[uint64]session)} }

func (t *Tracker) Open(p identity.Principal, expires time.Time) func() {
	t.mu.Lock()
	t.next++
	id := t.next
	epoch := id
	now := time.Now()
	for _, s := range t.sessions {
		if s.principal.ID == p.ID && s.principal.Generation == p.Generation && now.Before(s.expires) {
			epoch = s.epoch
			break
		}
	}
	t.sessions[id] = session{p, expires, epoch}
	t.mu.Unlock()
	return func() { t.mu.Lock(); defer t.mu.Unlock(); delete(t.sessions, id) }
}

func (t *Tracker) Online(now time.Time) []identity.Principal {
	t.mu.Lock()
	defer t.mu.Unlock()
	members := map[int64]identity.Principal{}
	for id, s := range t.sessions {
		if !now.Before(s.expires) {
			delete(t.sessions, id)
			continue
		}
		if p, ok := members[s.principal.ID]; !ok || p.Generation < s.principal.Generation {
			members[s.principal.ID] = s.principal
		}
	}
	out := make([]identity.Principal, 0, len(members))
	for _, p := range members {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// OnlineMembers applies the same session validity rule to viewers and listed members.
func (t *Tracker) OnlineMembers(ctx context.Context, viewer identity.Principal, check func(context.Context, identity.Principal) error) ([]string, error) {
	if err := check(ctx, viewer); err != nil {
		return nil, err
	}
	var names []string
	for _, p := range t.Online(time.Now()) {
		if check(ctx, p) == nil {
			names = append(names, p.Name)
		}
	}
	return names, nil
}

// Epoch identifies a continuous online period, across multiple connections.
func (t *Tracker) Epoch(p identity.Principal, now time.Time) uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.sessions {
		if s.principal.ID == p.ID && s.principal.Generation == p.Generation && now.Before(s.expires) {
			return s.epoch
		}
	}
	return 0
}
