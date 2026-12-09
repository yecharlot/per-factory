package persist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestShopStateSurvivesPERRestart(t *testing.T) {
	path := t.TempDir() + "/per-store"
	t.Setenv("PER_STORE_DIR", path)

	first, err := New()
	if err != nil {
		t.Fatal(err)
	}
	first.Products["p-1"] = map[string]any{
		"id": "p-1", "title": "Producto persistente", "stock": float64(4), "status": "listed",
	}
	first.VerP["p-1"] = 1
	first.Orders["o-1"] = map[string]any{
		"id": "o-1", "product_id": "p-1", "qty": float64(1), "status": "placed",
	}
	first.VerO["o-1"] = 1
	first.Chats["thread-1"] = []map[string]any{
		{"id": "m-1", "text": "Pedido recibido", "from": "shop"},
	}
	if err := first.Save(); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	if got := second.Products["p-1"]["title"]; got != "Producto persistente" {
		t.Fatalf("recovered product title = %v", got)
	}
	if got := second.Products["p-1"]["stock"]; got != float64(4) {
		t.Fatalf("recovered stock = %v", got)
	}
	if got := second.Orders["o-1"]["status"]; got != "placed" {
		t.Fatalf("recovered order status = %v", got)
	}
	if got := len(second.Chats["thread-1"]); got != 1 {
		t.Fatalf("recovered chat messages = %d, want 1", got)
	}
	if got := second.entity.Snapshot().Version; got != 1 {
		t.Fatalf("recovered PER version = %d, want 1", got)
	}
	if got := len(second.entity.History()); got != 1 {
		t.Fatalf("recovered causal history = %d, want 1", got)
	}
}

func TestNewDoesNotSeedDemoProducts(t *testing.T) {
	t.Setenv("PER_STORE_DIR", t.TempDir()+"/per-empty")
	store, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if len(store.Products) != 0 {
		t.Fatalf("new store seeded %d demo products; want empty catalog", len(store.Products))
	}
	if got := store.entity.Snapshot().Version; got != 0 {
		t.Fatalf("new organism version = %d, want 0", got)
	}
}

func TestLegacyJSONImportsOnceAndKeepsSourceFile(t *testing.T) {
	root := t.TempDir()
	legacyDir := filepath.Join(root, "legacy-data")
	if err := os.MkdirAll(legacyDir, 0o750); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PER_DATA_DIR", legacyDir)
	legacyPath := filepath.Join(legacyDir, "latati-per.json")
	legacy := shopState{
		Products: map[string]map[string]any{
			"p-old": {"id": "p-old", "title": "Datos anteriores", "stock": float64(7)},
		},
		Orders: map[string]map[string]any{
			"o-old": {"id": "o-old", "status": "placed"},
		},
		Chats: map[string][]map[string]any{
			"thread-old": {{"id": "m-old", "text": "Conservar"}},
		},
		VerP: map[string]uint64{"p-old": 3},
		VerO: map[string]uint64{"o-old": 1},
	}
	original, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, original, 0o600); err != nil {
		t.Fatal(err)
	}

	first, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if got := first.Products["p-old"]["title"]; got != "Datos anteriores" {
		t.Fatalf("imported product title = %v", got)
	}
	if got := first.Products["p-old"]["stock"]; got != float64(7) {
		t.Fatalf("imported stock = %v", got)
	}
	if got := first.VerP["p-old"]; got != 3 {
		t.Fatalf("imported product version = %d, want 3", got)
	}
	if got := first.entity.Snapshot().Version; got != 1 {
		t.Fatalf("PER version after one-time import = %d, want 1", got)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	preserved, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(preserved) != string(original) {
		t.Fatal("legacy JSON source was modified during migration")
	}

	second, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if got := second.entity.Snapshot().Version; got != 1 {
		t.Fatalf("PER version after restart = %d, want 1 (no duplicate import)", got)
	}
	if got := second.Products["p-old"]["title"]; got != "Datos anteriores" {
		t.Fatalf("recovered imported product title = %v", got)
	}
}

func TestInvalidLegacyJSONFailsWithoutCreatingPartialEntity(t *testing.T) {
	root := t.TempDir()
	legacyDir := filepath.Join(root, "legacy-data")
	if err := os.MkdirAll(legacyDir, 0o750); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PER_DATA_DIR", legacyDir)
	legacyPath := filepath.Join(root, "legacy.json")
	t.Setenv("LATATI_LEGACY_JSON_PATH", legacyPath)
	if err := os.WriteFile(legacyPath, []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(); err == nil {
		t.Fatal("expected invalid legacy JSON to stop startup")
	}
}
