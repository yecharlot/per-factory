package persist

import (
	"context"
	"sync"
)

// MemoryStore is a dev/prod-light stand-in until AtomicOutboxPersister from PER is wired.
// Generated apps keep the same call shape so swapping to PrismaTec-PER is mechanical.
type MemoryStore struct {
	mu    sync.Mutex
	Data  map[string]map[string]string
	Ver   map[string]uint64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{Data: map[string]map[string]string{}, Ver: map[string]uint64{}}
}

func (s *MemoryStore) Snapshot(_ context.Context, id string) (map[string]string, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.Data[id]
	if d == nil {
		return map[string]string{}, 0
	}
	cp := map[string]string{}
	for k, v := range d {
		cp[k] = v
	}
	return cp, s.Ver[id]
}

func (s *MemoryStore) Commit(_ context.Context, id string, expected uint64, next map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Ver[id] != expected {
		return errStale
	}
	cp := map[string]string{}
	for k, v := range next {
		cp[k] = v
	}
	s.Data[id] = cp
	s.Ver[id] = expected + 1
	return nil
}

var errStale = errString("stale version")
var errUnauthorized = errString("unauthorized")
var errInvariant = errString("invariant rejected")

type errString string

func (e errString) Error() string { return string(e) }

func ErrStale() error         { return errStale }
func ErrUnauthorized() error  { return errUnauthorized }
func ErrInvariant() error     { return errInvariant }
