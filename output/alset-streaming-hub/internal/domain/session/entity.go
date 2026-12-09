package session

import (
	"context"
	"strconv"

	"github.com/yecharlot/per-app-alset-streaming-hub/internal/auth"
	"github.com/yecharlot/per-app-alset-streaming-hub/internal/persist"
)

// Session — generated PER-style entity. Memory: room_id, status, publisher_id, quality, note

type Entity struct {
	store *persist.MemoryStore
}

func New(store *persist.MemoryStore) *Entity {
	return &Entity{store: store}
}

func (e *Entity) Read(ctx context.Context, id string) (map[string]string, uint64) {
	return e.store.Snapshot(ctx, id)
}

func (e *Entity) Start(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "session.write") {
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
	if err := applyStart(next, payload); err != nil {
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

func (e *Entity) Pause(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "session.write") {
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
	if err := applyPause(next, payload); err != nil {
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

func (e *Entity) Resume(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "session.write") {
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
	if err := applyResume(next, payload); err != nil {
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

func (e *Entity) End(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, "session.write") {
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
	if err := applyEnd(next, payload); err != nil {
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
	// invariant: legal_status_edge
	return nil
}

func applyStart(next, payload map[string]string) error {
	next["status"] = "live"
	return nil
}
func applyPause(next, payload map[string]string) error {
	next["status"] = "paused"
	return nil
}
func applyResume(next, payload map[string]string) error {
	next["status"] = "live"
	return nil
}
func applyEnd(next, payload map[string]string) error {
	next["status"] = "ended"
	return nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
func itoa(n int) string { return strconv.Itoa(n) }
