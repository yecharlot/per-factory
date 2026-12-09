package perruntime

import (
	"context"
	"testing"

	per "github.com/yecharlot/PrismaTec-PER/runtime"
)

type setValue struct {
	key   string
	value string
}

func (op setValue) Apply(state *per.MutableState) error {
	state.Set(op.key, op.value)
	return nil
}

func TestPERCommitSurvivesRuntimeRestart(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/organisms"
	identity := per.Identity{
		RootCID: "root:latati:product:p-100",
		NodeID:  "node:test",
		PeerID:  "peer:test",
	}

	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	entity, err := first.OpenEntity(ctx, identity, "catalog-owner",
		map[string][]string{"catalog-editor": {"catalog:write"}},
		[]string{"catalog-owner", "catalog-editor"},
		map[string]string{"status": "listed"})
	if err != nil {
		t.Fatal(err)
	}
	if entity.Snapshot().Version != 0 {
		t.Fatalf("initial version = %d, want 0", entity.Snapshot().Version)
	}

	_, err = first.Propose(ctx, identity.RootCID, per.TransitionRequest{
		ID:              "transition:product:p-100:1",
		ActorID:         "catalog-editor",
		Capability:      "catalog:write",
		ExpectedVersion: 0,
		Operation:       setValue{key: "title", value: "Producto real"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	recovered, err := second.OpenEntity(ctx, identity, "catalog-owner",
		map[string][]string{"catalog-editor": {"catalog:write"}},
		[]string{"catalog-owner", "catalog-editor"},
		map[string]string{"status": "listed"})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := recovered.Snapshot()
	if snapshot.Version != 1 {
		t.Fatalf("recovered version = %d, want 1", snapshot.Version)
	}
	if got, ok := snapshot.Value("title"); !ok || got != "Producto real" {
		t.Fatalf("recovered title = %q, present=%v", got, ok)
	}
	if len(recovered.History()) != 1 {
		t.Fatalf("causal history length = %d, want 1", len(recovered.History()))
	}
}

func TestPERRejectsUnauthenticatedActor(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/organisms"
	identity := per.Identity{RootCID: "root:test:unauthorized", NodeID: "node:test"}
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	_, err = r.OpenEntity(ctx, identity, "owner", nil, []string{"owner"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Propose(ctx, identity.RootCID, per.TransitionRequest{
		ID: "transition:unauthorized", ActorID: "forged-actor",
		Capability: "write", ExpectedVersion: 0,
		Operation: setValue{key: "x", value: "y"},
	})
	if err == nil {
		t.Fatal("expected PER to reject an unauthenticated actor")
	}
	if got := r.EntityMustNotChange(t, identity.RootCID); got != 0 {
		t.Fatalf("entity version after rejected proposal = %d, want 0", got)
	}
}

func (r *Runtime) EntityMustNotChange(t *testing.T, root per.RootCID) uint64 {
	t.Helper()
	entity, err := r.Entity(root)
	if err != nil {
		t.Fatal(err)
	}
	return entity.Snapshot().Version
}
