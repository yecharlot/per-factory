package persist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Store struct {
	mu       sync.Mutex
	path     string
	Products map[string]map[string]any `json:"products"`
	Orders   map[string]map[string]any `json:"orders"`
	Chats    map[string][]map[string]any `json:"chats"`
	VerP     map[string]uint64 `json:"ver_products"`
	VerO     map[string]uint64 `json:"ver_orders"`
}

func New() *Store {
	dir := os.Getenv("PER_DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	_ = os.MkdirAll(dir, 0o755)
	s := &Store{
		path:     filepath.Join(dir, "latati-per.json"),
		Products: map[string]map[string]any{},
		Orders:   map[string]map[string]any{},
		Chats:    map[string][]map[string]any{},
		VerP:     map[string]uint64{},
		VerO:     map[string]uint64{},
	}
	s.load()
	// seed demo catalog if empty
	if len(s.Products) == 0 {
		s.Products["p1"] = map[string]any{
			"id": "p1", "title": "Producto demo", "price": 25.0, "currency": "USD",
			"stock": 5, "status": "listed", "photo_url": "", "description": "Ejemplo PER",
		}
		s.VerP["p1"] = 1
		_ = s.Save()
	}
	return s
}

func (s *Store) load() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, s)
	if s.Products == nil {
		s.Products = map[string]map[string]any{}
	}
	if s.Orders == nil {
		s.Orders = map[string]map[string]any{}
	}
	if s.Chats == nil {
		s.Chats = map[string][]map[string]any{}
	}
	if s.VerP == nil {
		s.VerP = map[string]uint64{}
	}
	if s.VerO == nil {
		s.VerO = map[string]uint64{}
	}
}

func (s *Store) Save() error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) WithLock(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn()
}
