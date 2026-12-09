package persist

import (
	"testing"
)

func TestShopStateSurvivesPERRestart(t *testing.T) {
	path := t.TempDir() + "/per-store"
	t.Setenv("PER_DATA_DIR", path)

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
	t.Setenv("PER_DATA_DIR", t.TempDir()+"/per-empty")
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
