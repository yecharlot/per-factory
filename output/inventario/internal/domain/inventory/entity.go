package inventory

import (
	"context"
	"strconv"

	"github.com/yecharlot/per-app-inventario/internal/auth"
	"github.com/yecharlot/per-app-inventario/internal/persist"
)

// InventoryItem — generated PER-style entity. Memory: product_id, warehouse_id, quantity

type Entity struct {
	store *persist.MemoryStore
}

func New(store *persist.MemoryStore) *Entity {
	return &Entity{store: store}
}

func (e *Entity) Read(ctx context.Context, id string) (map[string]string, uint64) {
	return e.store.Snapshot(ctx, id)
}

func (e *Entity) Receive(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "inventory.write") {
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
	if err := applyReceive(next, payload); err != nil {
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

func (e *Entity) Dispatch(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "inventory.write") {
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
	if err := applyDispatch(next, payload); err != nil {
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

func (e *Entity) Adjust(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "inventory.adjust") {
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
	if err := applyAdjust(next, payload); err != nil {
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
	if atoi(m["quantity"]) < 0 {
		return persist.ErrInvariant()
	}
	if m["product_id"] == "" || m["warehouse_id"] == "" {
		return persist.ErrInvariant()
	}
	return nil
}

func applyReceive(next, payload map[string]string) error {
	d := atoi(payload["quantity"])
	if d <= 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) + d)
	return nil
}
func applyDispatch(next, payload map[string]string) error {
	d := atoi(payload["quantity"])
	if d <= 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) - d)
	return nil
}
func applyAdjust(next, payload map[string]string) error {
	d := atoi(payload["delta"])
	if d == 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) + d)
	return nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
func itoa(n int) string { return strconv.Itoa(n) }
