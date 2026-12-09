package account

import (
	"context"
	"strconv"

	"github.com/yecharlot/per-app-wallet-light/internal/auth"
	"github.com/yecharlot/per-app-wallet-light/internal/persist"
)

// Account — generated PER-style entity. Memory: owner, balance, currency, status

type Entity struct {
	store *persist.MemoryStore
}

func New(store *persist.MemoryStore) *Entity {
	return &Entity{store: store}
}

func (e *Entity) Read(ctx context.Context, id string) (map[string]string, uint64) {
	return e.store.Snapshot(ctx, id)
}

func (e *Entity) Open(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "wallet.credit") {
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
	if err := applyOpen(next, payload); err != nil {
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

func (e *Entity) Credit(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "wallet.credit") {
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
	if err := applyCredit(next, payload); err != nil {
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

func (e *Entity) Debit(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "wallet.debit") {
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
	if err := applyDebit(next, payload); err != nil {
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

func (e *Entity) Freeze(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "wallet.debit") {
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
	if err := applyFreeze(next, payload); err != nil {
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
	// invariant: legal_status_edge
	return nil
}

func applyOpen(next, payload map[string]string) error {
	next["status"] = "open"
	return nil
}
func applyCredit(next, payload map[string]string) error {
	d := atoi(payload["quantity"])
	if d <= 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) + d)
	return nil
}
func applyDebit(next, payload map[string]string) error {
	d := atoi(payload["quantity"])
	if d <= 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) - d)
	return nil
}
func applyFreeze(next, payload map[string]string) error {
	next["status"] = "frozen"
	return nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
func itoa(n int) string { return strconv.Itoa(n) }
