package main

func persistSource() string {
	return `package persist

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// MemoryStore: persistencia durable con versionado optimista (data/per-store.json).
type MemoryStore struct {
	mu   sync.Mutex
	path string
	Data map[string]map[string]string
	Ver  map[string]uint64
}

func NewMemoryStore() *MemoryStore {
	dir := os.Getenv("PER_DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	_ = os.MkdirAll(dir, 0o755)
	s := &MemoryStore{
		path: filepath.Join(dir, "per-store.json"),
		Data: map[string]map[string]string{},
		Ver:  map[string]uint64{},
	}
	s.load()
	return s
}

func (s *MemoryStore) load() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var fs struct {
		Data map[string]map[string]string
		Ver  map[string]uint64
	}
	// accept both lower-case keys via intermediate map
	var raw map[string]json.RawMessage
	if json.Unmarshal(b, &raw) != nil {
		return
	}
	if v, ok := raw["data"]; ok {
		_ = json.Unmarshal(v, &s.Data)
	} else if v, ok := raw["Data"]; ok {
		_ = json.Unmarshal(v, &s.Data)
	}
	if v, ok := raw["ver"]; ok {
		_ = json.Unmarshal(v, &s.Ver)
	} else if v, ok := raw["Ver"]; ok {
		_ = json.Unmarshal(v, &s.Ver)
	}
	if s.Data == nil {
		s.Data = map[string]map[string]string{}
	}
	if s.Ver == nil {
		s.Ver = map[string]uint64{}
	}
	_ = fs
}

func (s *MemoryStore) saveLocked() error {
	payload := map[string]any{
		"data": s.Data,
		"ver":  s.Ver,
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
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
	prev := s.Data[id]
	prevVer := s.Ver[id]
	s.Data[id] = cp
	s.Ver[id] = expected + 1
	if err := s.saveLocked(); err != nil {
		if prev == nil {
			delete(s.Data, id)
		} else {
			s.Data[id] = prev
		}
		s.Ver[id] = prevVer
		return err
	}
	return nil
}

var errStale = errString("stale version")
var errUnauthorized = errString("unauthorized")
var errInvariant = errString("invariant rejected")

type errString string

func (e errString) Error() string { return string(e) }

func ErrStale() error        { return errStale }
func ErrUnauthorized() error { return errUnauthorized }
func ErrInvariant() error    { return errInvariant }
`
}
