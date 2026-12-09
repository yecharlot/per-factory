package persist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	per "github.com/yecharlot/PrismaTec-PER/runtime"
)

const (
	stateKey      = "latati.shop.state"
	serviceActor  = "latati-service"
	writeCapability = "latati:shop:write"
)

var ErrInvalidStoreState = errors.New("latati: invalid persisted shop state")

type Store struct {
	mu       sync.Mutex
	Products map[string]map[string]any `json:"products"`
	Orders   map[string]map[string]any `json:"orders"`
	Chats    map[string][]map[string]any `json:"chats"`
	VerP     map[string]uint64          `json:"ver_products"`
	VerO     map[string]uint64          `json:"ver_orders"`
	Interests []map[string]any          `json:"interests"`
	Profile map[string]any              `json:"profile"`
	Photos map[string]string            `json:"photos"`
	OrdersSeen bool                     `json:"orders_seen"`

	runtime *per.IPFSStore
	entity  *per.Entity
}

type shopState struct {
	Products map[string]map[string]any `json:"products"`
	Orders   map[string]map[string]any `json:"orders"`
	Chats    map[string][]map[string]any `json:"chats"`
	VerP     map[string]uint64          `json:"ver_products"`
	VerO     map[string]uint64          `json:"ver_orders"`
	Interests []map[string]any          `json:"interests"`
	Profile map[string]any              `json:"profile"`
	Photos map[string]string            `json:"photos"`
	OrdersSeen bool                     `json:"orders_seen"`
}

type serviceAuthenticator struct{}

func (serviceAuthenticator) Authenticate(_ context.Context, actorID string) error {
	if actorID != serviceActor {
		return errors.New("latati: unauthenticated service actor")
	}
	return nil
}

type replaceShopState struct{ encoded string }

func (op replaceShopState) Apply(state *per.MutableState) error {
	state.Set(stateKey, op.encoded)
	return nil
}

// New opens the real PER content-addressed store and recovers the shop organism.
// The shop is one aggregate so inventory reservation and order creation commit together.
func New() (*Store, error) {
	dir := os.Getenv("PER_STORE_DIR")
	if dir == "" {
		if legacyDir := os.Getenv("PER_DATA_DIR"); legacyDir != "" {
			dir = filepath.Join(legacyDir, "per")
		} else {
			dir = filepath.Join("data", "per")
		}
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Clean(dir)), 0o750); err != nil {
		return nil, fmt.Errorf("latati: create data parent: %w", err)
	}
	runtime, err := per.OpenIPFSStore(dir)
	if err != nil {
		return nil, fmt.Errorf("latati: open PER store: %w", err)
	}

	initial, err := json.Marshal(emptyShopState())
	if err != nil {
		_ = runtime.Close()
		return nil, err
	}
	identity := per.Identity{
		RootCID: per.RootCID("root:latati:shop:default"),
		NodeID:  per.NodeID(envOr("PER_NODE_ID", "latati-node")),
		PeerID:  per.PeerID(os.Getenv("PER_PEER_ID")),
	}
	entity, err := per.RecoverEntity(context.Background(), per.Config{
		Identity:      identity,
		Authority:     per.NewAuthority(serviceActor, nil),
		Initial:       map[string]string{stateKey: string(initial)},
		Authenticator: serviceAuthenticator{},
		Persister:     runtime,
		Outbox:        runtime,
	})
	if err != nil {
		_ = runtime.Close()
		return nil, fmt.Errorf("latati: recover shop organism: %w", err)
	}

	store := &Store{runtime: runtime, entity: entity}
	if err := store.restore(entity.Snapshot()); err != nil {
		_ = runtime.Close()
		return nil, err
	}
	if entity.Snapshot().Version == 0 {
		legacyPath := legacyJSONPath()
		if err := store.importLegacy(legacyPath); err != nil {
			_ = runtime.Close()
			return nil, err
		}
	}
	return store, nil
}

func legacyJSONPath() string {
	if configured := os.Getenv("LATATI_LEGACY_JSON_PATH"); configured != "" {
		return configured
	}
	if legacyDir := os.Getenv("PER_DATA_DIR"); legacyDir != "" {
		return filepath.Join(legacyDir, "latati-per.json")
	}
	return filepath.Join("data", "latati-per.json")
}

func (s *Store) importLegacy(path string) error {
	encoded, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("latati: read legacy JSON store: %w", err)
	}
	var state shopState
	if err := json.Unmarshal(encoded, &state); err != nil {
		return fmt.Errorf("latati: decode legacy JSON store: %w", err)
	}
	if state.Products == nil {
		state.Products = map[string]map[string]any{}
	}
	if state.Orders == nil {
		state.Orders = map[string]map[string]any{}
	}
	if state.Chats == nil {
		state.Chats = map[string][]map[string]any{}
	}
	if state.VerP == nil {
		state.VerP = map[string]uint64{}
	}
	if state.VerO == nil {
		state.VerO = map[string]uint64{}
	}
	if state.Interests == nil { state.Interests = []map[string]any{} }
	if state.Profile == nil { state.Profile = map[string]any{} }
	if state.Photos == nil { state.Photos = map[string]string{} }
	if len(state.Products)+len(state.Orders)+len(state.Chats) == 0 {
		return nil
	}
	s.Products, s.Orders, s.Chats = state.Products, state.Orders, state.Chats
	s.VerP, s.VerO = state.VerP, state.VerO
	s.Interests, s.Profile, s.Photos, s.OrdersSeen = state.Interests, state.Profile, state.Photos, state.OrdersSeen
	if err := s.Save(); err != nil {
		return fmt.Errorf("latati: import legacy JSON into PER: %w", err)
	}
	return nil
}

func emptyShopState() shopState {
	return shopState{
		Products: map[string]map[string]any{},
		Orders:   map[string]map[string]any{},
		Chats:    map[string][]map[string]any{},
		VerP:     map[string]uint64{},
		VerO:     map[string]uint64{},
		Interests: []map[string]any{},
		Profile: map[string]any{},
		Photos: map[string]string{},
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func (s *Store) Close() error {
	if s == nil || s.runtime == nil {
		return nil
	}
	return s.runtime.Close()
}

func (s *Store) restore(snapshot per.Snapshot) error {
	encoded, ok := snapshot.Value(stateKey)
	if !ok {
		return ErrInvalidStoreState
	}
	var state shopState
	if err := json.Unmarshal([]byte(encoded), &state); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidStoreState, err)
	}
	if state.Products == nil || state.Orders == nil || state.Chats == nil || state.VerP == nil || state.VerO == nil {
		return ErrInvalidStoreState
	}
	s.Products, s.Orders, s.Chats = state.Products, state.Orders, state.Chats
	s.VerP, s.VerO = state.VerP, state.VerO
	s.Interests, s.Profile, s.Photos, s.OrdersSeen = state.Interests, state.Profile, state.Photos, state.OrdersSeen
	if s.Interests == nil { s.Interests = []map[string]any{} }; if s.Profile == nil { s.Profile = map[string]any{} }; if s.Photos == nil { s.Photos = map[string]string{} }
	return nil
}

// Save commits the entire shop aggregate through PER's sole transition boundary.
// On failure, in-memory maps are restored to the last committed PER snapshot.
func (s *Store) Save() error {
	if s == nil || s.entity == nil {
		return errors.New("latati: store is not open")
	}
	state := shopState{
		Products: s.Products,
		Orders:   s.Orders,
		Chats:    s.Chats,
		VerP:     s.VerP,
		VerO:     s.VerO,
		Interests: s.Interests,
		Profile: s.Profile,
		Photos: s.Photos,
		OrdersSeen: s.OrdersSeen,
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return err
	}
	snapshot := s.entity.Snapshot()
	request := per.TransitionRequest{
		ID:              fmt.Sprintf("latati-shop-state-%d-%d", time.Now().UTC().UnixNano(), snapshot.Version),
		ActorID:         serviceActor,
		Capability:      writeCapability,
		ExpectedVersion: snapshot.Version,
		Operation:       replaceShopState{encoded: string(encoded)},
	}
	if _, err := s.entity.RequestTransition(context.Background(), request); err != nil {
		if restoreErr := s.restore(snapshot); restoreErr != nil {
			return errors.Join(err, restoreErr)
		}
		return fmt.Errorf("latati: PER transition rejected: %w", err)
	}
	return nil
}

func (s *Store) WithLock(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn()
}


// ExportBackup writes a consistent full PER backup while excluding concurrent
// La Tati aggregate mutations. The returned manifest contains only metadata.
func (s *Store) ExportBackup(ctx context.Context, dst io.Writer) (per.BackupManifest, error) {
	if s == nil || s.runtime == nil || dst == nil {
		return per.BackupManifest{}, errors.New("latati: store is not open")
	}
	var manifest per.BackupManifest
	err := s.WithLock(func() error {
		var exportErr error
		manifest, exportErr = s.runtime.ExportBackup(ctx, dst)
		return exportErr
	})
	if err != nil {
		return per.BackupManifest{}, err
	}
	return manifest, nil
}
