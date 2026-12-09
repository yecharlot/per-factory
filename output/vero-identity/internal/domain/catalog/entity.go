package catalog

import (
	"context"
	"strconv"

	"github.com/yecharlot/per-app-vero-identity/internal/auth"
	"github.com/yecharlot/per-app-vero-identity/internal/persist"
)

// CatalogItem — generated PER-style entity. Memory: title, price, currency, status, photo_url

type Entity struct {
	store *persist.MemoryStore
}

func New(store *persist.MemoryStore) *Entity {
	return &Entity{store: store}
}

func (e *Entity) Read(ctx context.Context, id string) (map[string]string, uint64) {
	return e.store.Snapshot(ctx, id)
}

func (e *Entity) List(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "catalog.write") {
		return 0, persist.ErrUnauthorized()
	}
	cur, ver := e.store.Snapshot(ctx, id)
	if ver != expected {
		return 0, persist.ErrStale()
	}
	next := map[string]string{}
	for k, v := range cur {
		next[k] = v
	}
	for k, v := range payload {
		if k == "quantity" || k == "delta" {
			continue
		}
		next[k] = v
	}
	if err := applyList(next, payload); err != nil {
		return 0, err
	}
	if err := checkInvariants(next); err != nil {
		return 0, err
	}
	if err := e.store.Commit(ctx, id, expected, next); err != nil {
		return 0, err
	}
	return expected + 1, nil
}

func (e *Entity) Hide(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "catalog.write") {
		return 0, persist.ErrUnauthorized()
	}
	cur, ver := e.store.Snapshot(ctx, id)
	if ver != expected {
		return 0, persist.ErrStale()
	}
	next := map[string]string{}
	for k, v := range cur {
		next[k] = v
	}
	for k, v := range payload {
		if k == "quantity" || k == "delta" {
			continue
		}
		next[k] = v
	}
	if err := applyHide(next, payload); err != nil {
		return 0, err
	}
	if err := checkInvariants(next); err != nil {
		return 0, err
	}
	if err := e.store.Commit(ctx, id, expected, next); err != nil {
		return 0, err
	}
	return expected + 1, nil
}

func checkInvariants(m map[string]string) error {
	if m["amount"] != "" && atoi(m["amount"]) <= 0 {
		return persist.ErrInvariant()
	}
	return nil
}

func applyList(next, payload map[string]string) error {
	next["status"] = "listed"
	return nil
}
func applyHide(next, payload map[string]string) error {
	next["status"] = "hidden"
	return nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
func itoa(n int) string { return strconv.Itoa(n) }
