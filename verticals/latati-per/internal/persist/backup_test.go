package persist

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

func TestStoreBackupRestoresLaTatiAggregateAndRetainsPreviousStore(t *testing.T) {
	ctx := context.Background()
	sourcePath := filepath.Join(t.TempDir(), "source")
	t.Setenv("PER_STORE_DIR", sourcePath)
	source, err := New()
	if err != nil {
		t.Fatal(err)
	}
	source.Products["p-source"] = map[string]any{"id": "p-source", "title": "Producto respaldado", "stock": float64(8)}
	source.Orders["o-source"] = map[string]any{"id": "o-source", "status": "pending"}
	source.VerP["p-source"] = 2
	source.VerO["o-source"] = 1
	if err := source.Save(); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	manifest, err := source.ExportBackup(ctx, &archive)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.EntryCount == 0 || manifest.SHA256 == "" {
		t.Fatalf("invalid export manifest: %+v", manifest)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "production-per")
	t.Setenv("PER_STORE_DIR", target)
	previous, err := New()
	if err != nil {
		t.Fatal(err)
	}
	previous.Products["p-old"] = map[string]any{"id": "p-old", "title": "Estado anterior"}
	if err := previous.Save(); err != nil {
		t.Fatal(err)
	}
	if err := previous.Close(); err != nil {
		t.Fatal(err)
	}

	restored, previousPath, err := RestoreBackupToPath(ctx, target, bytes.NewReader(archive.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if restored.SHA256 != manifest.SHA256 || previousPath == "" {
		t.Fatalf("restore manifest=%+v previousPath=%q", restored, previousPath)
	}
	if _, err := filepath.Abs(previousPath); err != nil {
		t.Fatal(err)
	}
	if _, err := New(); err == nil {
		// New must not open a second Pebble handle while the verification store
		// below is still open; the check is performed after opening explicitly.
		t.Fatal("expected PER_STORE_DIR environment to be reset before reopening")
	}

	t.Setenv("PER_STORE_DIR", target)
	recovered, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if got := recovered.Products["p-source"]["title"]; got != "Producto respaldado" {
		t.Fatalf("restored product title=%v", got)
	}
	if got := recovered.Orders["o-source"]["status"]; got != "pending" {
		t.Fatalf("restored order status=%v", got)
	}
	if _, exists := recovered.Products["p-old"]; exists {
		t.Fatal("previous store state leaked into restored PER store")
	}
	if got := recovered.entity.Snapshot().Version; got != 1 {
		t.Fatalf("restored PER version=%d, want 1", got)
	}
	if err := recovered.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PER_STORE_DIR", previousPath)
	rollback, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer rollback.Close()
	if got := rollback.Products["p-old"]["title"]; got != "Estado anterior" {
		t.Fatalf("retained previous store title=%v", got)
	}
}
