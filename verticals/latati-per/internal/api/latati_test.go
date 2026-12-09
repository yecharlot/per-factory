package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yecharlot/per-app-latati/internal/persist"
)

func TestOrderAndStockReservationPersistAsOnePERCommit(t *testing.T) {
	t.Setenv("PER_STORE_DIR", t.TempDir()+"/shop")
	store, err := persist.New()
	if err != nil {
		t.Fatal(err)
	}
	store.Products["p-1"] = map[string]any{
		"id": "p-1", "title": "Camisa", "stock": float64(5), "status": "listed",
	}
	store.VerP["p-1"] = 1
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}

	handler := (&Server{Store: store}).Handler()
	body := []byte(`{"product_id":"p-1","qty":2,"customer":"test"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/latati/order", bytes.NewReader(body))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("create order status = %d, body=%s", res.Code, res.Body.String())
	}
	var response struct {
		OK    bool           `json:"ok"`
		Order map[string]any `json:"order"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.OK || response.Order["id"] == nil {
		t.Fatalf("unexpected order response: %+v", response)
	}
	if got := store.Products["p-1"]["stock"]; got != float64(3) {
		t.Fatalf("stock after reservation = %v, want 3", got)
	}
	if len(store.Orders) != 1 {
		t.Fatalf("orders = %d, want 1", len(store.Orders))
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	recovered, err := persist.New()
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	if got := recovered.Products["p-1"]["stock"]; got != float64(3) {
		t.Fatalf("recovered stock = %v, want 3", got)
	}
	if len(recovered.Orders) != 1 {
		t.Fatalf("recovered orders = %d, want 1", len(recovered.Orders))
	}
}

func TestOrderRejectsInsufficientStockWithoutMutation(t *testing.T) {
	t.Setenv("PER_STORE_DIR", t.TempDir()+"/shop")
	store, err := persist.New()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	store.Products["p-1"] = map[string]any{"id": "p-1", "stock": float64(1)}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	beforeOrders := len(store.Orders)
	handler := (&Server{Store: store}).Handler()
	req := httptest.NewRequest(http.MethodPost, "/api/latati/order",
		bytes.NewBufferString(`{"product_id":"p-1","qty":2}`))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", res.Code)
	}
	if got := store.Products["p-1"]["stock"]; got != float64(1) {
		t.Fatalf("stock after rejected order = %v, want 1", got)
	}
	if len(store.Orders) != beforeOrders {
		t.Fatalf("orders after rejected request = %d, want %d", len(store.Orders), beforeOrders)
	}
}

func TestAdminEndpointFailsClosedWithoutConfiguredSecret(t *testing.T) {
	t.Setenv("LATATI_ADMIN_TOKEN", "")
	t.Setenv("PER_STORE_DIR", t.TempDir()+"/shop")
	store, err := persist.New()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler := (&Server{Store: store}).Handler()
	req := httptest.NewRequest(http.MethodPost, "/api/latati/admin/product",
		bytes.NewBufferString(`{"id":"p-1","title":"No auth"}`))
	req.Header.Set("Authorization", "Bearer anything")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", res.Code)
	}
	if len(store.Products) != 0 {
		t.Fatal("unauthenticated request mutated product catalog")
	}
}

func TestCORSAllowsOnlyConfiguredOrigin(t *testing.T) {
	t.Setenv("LATATI_ALLOWED_ORIGINS", "https://shop.example, https://manager.example")
	handler := withCORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	allowed := httptest.NewRecorder()
	allowedReq := httptest.NewRequest(http.MethodOptions, "/api/latati/catalog", nil)
	allowedReq.Header.Set("Origin", "https://shop.example")
	handler.ServeHTTP(allowed, allowedReq)
	if allowed.Code != http.StatusNoContent {
		t.Fatalf("allowed preflight status = %d, want 204", allowed.Code)
	}
	if got := allowed.Header().Get("Access-Control-Allow-Origin"); got != "https://shop.example" {
		t.Fatalf("allowed origin header = %q", got)
	}

	rejected := httptest.NewRecorder()
	rejectedReq := httptest.NewRequest(http.MethodOptions, "/api/latati/catalog", nil)
	rejectedReq.Header.Set("Origin", "https://attacker.example")
	handler.ServeHTTP(rejected, rejectedReq)
	if rejected.Code != http.StatusForbidden {
		t.Fatalf("rejected preflight status = %d, want 403", rejected.Code)
	}
	if got := rejected.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("rejected origin received CORS permission %q", got)
	}
}

func TestCORSFailsClosedWhenNoOriginsConfigured(t *testing.T) {
	t.Setenv("LATATI_ALLOWED_ORIGINS", "")
	handler := withCORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodOptions, "/api/latati/catalog", nil)
	req.Header.Set("Origin", "https://shop.example")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 when origin allowlist is empty", res.Code)
	}
}
