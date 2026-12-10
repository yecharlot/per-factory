// Package perruntime binds Factory applications to the pinned PrismaTec-PER runtime.
// It deliberately contains no substitute entity model or persistence implementation.
package perruntime

import (
	"context"
	"errors"
	"fmt"
	"sync"

	per "github.com/yecharlot/PrismaTec-PER/runtime"
)

var ErrUnknownEntity = errors.New("per-factory: entity has not been opened")

// ActorAuthenticator accepts actor IDs only after the application authentication
// boundary has established them. It does not interpret bearer tokens or roles.
type ActorAuthenticator struct {
	actors map[string]struct{}
}

func NewActorAuthenticator(authenticatedActors ...string) *ActorAuthenticator {
	actors := make(map[string]struct{}, len(authenticatedActors))
	for _, actor := range authenticatedActors {
		if actor != "" {
			actors[actor] = struct{}{}
		}
	}
	return &ActorAuthenticator{actors: actors}
}

func (a *ActorAuthenticator) Authenticate(_ context.Context, actorID string) error {
	if a == nil || actorID == "" {
		return errors.New("per-factory: unauthenticated actor")
	}
	if _, ok := a.actors[actorID]; !ok {
		return errors.New("per-factory: unauthenticated actor")
	}
	return nil
}

// Runtime owns one Pebble-backed PER IPFSStore and the recovered in-process
// handles. The underlying runtime remains the sole authority for entity state,
// causal evidence, version checks, atomic commits and recovery.
type Runtime struct {
	store *per.IPFSStore
	mu     sync.RWMutex
	entities map[per.RootCID]*per.Entity
}

func Open(path string) (*Runtime, error) {
	store, err := per.OpenIPFSStore(path)
	if err != nil {
		return nil, fmt.Errorf("per-factory: open PER IPFS store: %w", err)
	}
	return &Runtime{store: store, entities: make(map[per.RootCID]*per.Entity)}, nil
}

func (r *Runtime) Close() error {
	if r == nil || r.store == nil {
		return nil
	}
	return r.store.Close()
}

// OpenEntity recovers an existing RootCID history or creates its version-zero
// entity. RootCID is stable identity; NodeID and PeerID describe custody/transport.
// authenticatedActors must come from the host application's verified identity layer.
func (r *Runtime) OpenEntity(
	ctx context.Context,
	identity per.Identity,
	ownerID string,
	grants map[string][]string,
	authenticatedActors []string,
	initial map[string]string,
	invariants ...per.Invariant,
) (*per.Entity, error) {
	if r == nil || r.store == nil || identity.RootCID == "" || ownerID == "" {
		return nil, per.ErrInvalidConfig
	}
	r.mu.RLock()
	existing := r.entities[identity.RootCID]
	r.mu.RUnlock()
	if existing != nil {
		return existing, nil
	}

	config := per.Config{
		Identity: identity,
		Authority: per.NewAuthority(ownerID, grants),
		Initial: initial,
		Authenticator: NewActorAuthenticator(authenticatedActors...),
		Persister: r.store,
		Outbox: r.store,
		Invariants: invariants,
	}
	entity, err := per.RecoverEntity(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("per-factory: recover RootCID %q: %w", identity.RootCID, err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if existing = r.entities[identity.RootCID]; existing != nil {
		return existing, nil
	}
	r.entities[identity.RootCID] = entity
	return entity, nil
}

// Entity returns an already opened/recovered organism without creating authority.
func (r *Runtime) Entity(root per.RootCID) (*per.Entity, error) {
	if r == nil {
		return nil, ErrUnknownEntity
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	entity := r.entities[root]
	if entity == nil {
		return nil, ErrUnknownEntity
	}
	return entity, nil
}

// Propose forwards the transition unchanged to PER's sole commit boundary.
func (r *Runtime) Propose(ctx context.Context, root per.RootCID, request per.TransitionRequest) (per.Evidence, error) {
	entity, err := r.Entity(root)
	if err != nil {
		return per.Evidence{}, err
	}
	return entity.RequestTransition(ctx, request)
}

// Store exposes only the concrete PER store for host integrations that need
// block, outbox or recovery operations; it does not expose an alternate writer.
func (r *Runtime) Store() *per.IPFSStore {
	if r == nil {
		return nil
	}
	return r.store
}
