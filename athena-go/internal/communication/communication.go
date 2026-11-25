package communication

import (
	"context"
	"errors"
	"sync"
	"time"

	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/presence"
)

type Message struct{ From, Text, Kind string }
type Messenger interface {
	Waterball(context.Context, identity.Principal, string, string) error
	Talk(context.Context, identity.Principal, string, string) error
	JoinRoom(context.Context, identity.Principal, bool) error
	Chat(context.Context, identity.Principal, string) error
	Mute(context.Context, identity.Principal, string, bool) error
	Receive(context.Context, identity.Principal) ([]Message, error)
}

type memberKey struct {
	id, generation int64
	epoch          uint64
}

func (s *Service) key(p identity.Principal) memberKey {
	return memberKey{p.ID, p.Generation, s.tracker.Epoch(p, time.Now())}
}

type Service struct {
	mu      sync.Mutex
	tracker *presence.Tracker
	check   func(context.Context, identity.Principal) error
	pending map[memberKey][]Message
	room    map[memberKey]bool
	muted   map[int64]bool
}

func New(tracker *presence.Tracker, check func(context.Context, identity.Principal) error) *Service {
	return &Service{tracker: tracker, check: check, pending: make(map[memberKey][]Message), room: make(map[memberKey]bool), muted: make(map[int64]bool)}
}
func (s *Service) online(ctx context.Context, p identity.Principal) (map[string]identity.Principal, error) {
	if err := s.check(ctx, p); err != nil {
		return nil, err
	}
	members := map[string]identity.Principal{}
	for _, m := range s.tracker.Online(time.Now()) {
		if s.check(ctx, m) == nil {
			members[m.Name] = m
		}
	}
	if current, ok := members[p.Name]; !ok || s.key(current) != s.key(p) {
		return nil, identity.ErrUnavailable
	}
	return members, nil
}
func (s *Service) Waterball(ctx context.Context, p identity.Principal, to, text string) error {
	return s.send(ctx, p, to, text, "waterball")
}
func (s *Service) send(ctx context.Context, p identity.Principal, to, text, kind string) error {
	if !article.ValidTitle(text) {
		return article.ErrInvalidText
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	members, err := s.online(ctx, p)
	if err != nil {
		return err
	}
	s.prune(members)
	if s.muted[p.ID] {
		return identity.ErrDenied
	}
	recipient, ok := members[to]
	if !ok {
		return identity.ErrUnavailable
	}
	k := s.key(recipient)
	if len(s.pending[k]) >= 100 {
		return errors.New("即時訊息佇列已滿")
	}
	s.pending[k] = append(s.pending[k], Message{From: p.Name, Text: article.PlainText(text), Kind: kind})
	return nil
}
func (s *Service) prune(members map[string]identity.Principal) {
	active := map[memberKey]bool{}
	for _, p := range members {
		active[s.key(p)] = true
	}
	for k := range s.pending {
		if !active[k] {
			delete(s.pending, k)
		}
	}
	for k := range s.room {
		if !active[k] {
			delete(s.room, k)
		}
	}
}
func (s *Service) Receive(ctx context.Context, p identity.Principal) ([]Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	members, err := s.online(ctx, p)
	if err != nil {
		return nil, err
	}
	s.prune(members)
	messages := s.pending[s.key(p)]
	delete(s.pending, s.key(p))
	return messages, nil
}

func (s *Service) Talk(ctx context.Context, p identity.Principal, to, text string) error {
	return s.send(ctx, p, to, text, "talk")
}

func (s *Service) JoinRoom(ctx context.Context, p identity.Principal, join bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	members, err := s.online(ctx, p)
	if err != nil {
		return err
	}
	s.prune(members)
	if join {
		s.room[s.key(p)] = true
	} else {
		delete(s.room, s.key(p))
	}
	return nil
}
func (s *Service) Chat(ctx context.Context, p identity.Principal, text string) error {
	if !article.ValidTitle(text) {
		return article.ErrInvalidText
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	members, err := s.online(ctx, p)
	if err != nil {
		return err
	}
	s.prune(members)
	if !s.room[s.key(p)] || s.muted[p.ID] {
		return identity.ErrDenied
	}
	for k := range s.room {
		if len(s.pending[k]) >= 100 {
			return errors.New("即時訊息佇列已滿")
		}
	}
	for k := range s.room {
		s.pending[k] = append(s.pending[k], Message{From: p.Name, Text: article.PlainText(text), Kind: "chat"})
	}
	return nil
}
func (s *Service) Mute(ctx context.Context, p identity.Principal, name string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	members, err := s.online(ctx, p)
	if err != nil {
		return err
	}
	if !p.Staff && !p.SystemAdmin {
		return identity.ErrDenied
	}
	target, ok := members[name]
	if !ok {
		return identity.ErrUnavailable
	}
	if on {
		s.muted[target.ID] = true
	} else {
		delete(s.muted, target.ID)
	}
	return nil
}
