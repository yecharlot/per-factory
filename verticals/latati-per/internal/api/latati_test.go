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
		"id": "p-1", "title": "Camisa", "price": float64(10), "currency": "CUP", "stock": float64(5), "status": "listed",
	}
	store.VerP["p-1"] = 1
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}

	handler := (&Server{Store: store}).Handler()
	body := []byte(`{"product_id":"p-1","qty":2,"customer":"test","thread":"thread-1","client_name":"Test","client_phone":"123456","delivery_type":"pickup"}`)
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
	store.Products["p-1"] = map[string]any{"id": "p-1", "title":"Camisa", "price":float64(10), "stock": float64(1)}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	beforeOrders := len(store.Orders)
	handler := (&Server{Store: store}).Handler()
	req := httptest.NewRequest(http.MethodPost, "/api/latati/order",
		bytes.NewBufferString(`{"product_id":"p-1","qty":2,"thread":"thread-1","client_name":"Test","client_phone":"123456"}`))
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


func TestCartOrderCreatesPricedLinesAndCancellationRestoresTrackedStock(t *testing.T) {
	t.Setenv("PER_STORE_DIR",t.TempDir()+"/shop")
	store,err:=persist.New(); if err!=nil { t.Fatal(err) }; defer store.Close()
	store.Products["p-a"]=map[string]any{"id":"p-a","title":"Pan","price":float64(5),"currency":"CUP","stock":float64(3),"status":"listed"}
	store.Products["p-b"]=map[string]any{"id":"p-b","title":"Leche","price":float64(10),"currency":"CUP","stock":float64(2),"status":"listed"}
	if err:=store.Save(); err!=nil { t.Fatal(err) }
	t.Setenv("LATATI_ADMIN_TOKEN","0123456789abcdef0123456789abcdef")
	t.Setenv("LATATI_ADMIN_PIN","4321")
	h:=(&Server{Store:store}).Handler()
	req:=httptest.NewRequest(http.MethodPost,"/api/latati/order",bytes.NewBufferString(`{"thread":"th-1","client_name":"Ana","client_phone":"123456","items":[{"product_id":"p-a","qty":2},{"product_id":"p-b","qty":1}]}`))
	req.Header.Set("Content-Type","application/json"); req.Header.Set("X-LaTati-Thread","th-1")
	res:=httptest.NewRecorder(); h.ServeHTTP(res,req)
	if res.Code!=http.StatusOK { t.Fatalf("create status=%d body=%s",res.Code,res.Body.String()) }
	var created struct { Order map[string]any `json:"order"` }; if err:=json.Unmarshal(res.Body.Bytes(),&created); err!=nil { t.Fatal(err) }
	o:=created.Order
	if o["status"]!="requested" || o["total"]!=float64(20) || len(o["lines"].([]any))!=2 { t.Fatalf("unexpected order: %#v",o) }
	if store.Products["p-a"]["stock"]!=float64(1) || store.Products["p-b"]["stock"]!=float64(1) { t.Fatal("stock was not reserved for every line") }
	login:=httptest.NewRecorder(); reqLogin:=httptest.NewRequest(http.MethodPost,"/api/latati/gestor/login",bytes.NewBufferString(`{"pin":"4321"}`)); reqLogin.Header.Set("Content-Type","application/json"); h.ServeHTTP(login,reqLogin)
	var auth struct{Token string `json:"token"`}; _=json.Unmarshal(login.Body.Bytes(),&auth)
	id,_:=o["id"].(string)
	cancel:=httptest.NewRequest(http.MethodPost,"/api/latati/order/"+id+"/status",bytes.NewBufferString(`{"status":"cancelled","reason":"test"}`)); cancel.Header.Set("Content-Type","application/json"); cancel.Header.Set("X-LaTati-Token",auth.Token)
	cancelRes:=httptest.NewRecorder(); h.ServeHTTP(cancelRes,cancel)
	if cancelRes.Code!=http.StatusOK { t.Fatalf("cancel status=%d body=%s",cancelRes.Code,cancelRes.Body.String()) }
	if store.Products["p-a"]["stock"]!=float64(3) || store.Products["p-b"]["stock"]!=float64(2) { t.Fatal("cancellation did not release all reserved stock") }
}

func TestCustomerCanCancelOnlyOwnRequestedOrder(t *testing.T) {
	t.Setenv("PER_STORE_DIR",t.TempDir()+"/shop")
	store,err:=persist.New(); if err!=nil { t.Fatal(err) }; defer store.Close()
	store.Products["p-1"]=map[string]any{"id":"p-1","title":"Cafe","price":float64(8),"stock":float64(2)}
	if err:=store.Save(); err!=nil { t.Fatal(err) }
	h:=(&Server{Store:store}).Handler()
	create:=httptest.NewRequest(http.MethodPost,"/api/latati/order",bytes.NewBufferString(`{"thread":"customer-a","client_name":"Ana","client_phone":"123456","items":[{"product_id":"p-1","qty":1}]}`))
	create.Header.Set("Content-Type","application/json"); create.Header.Set("X-LaTati-Thread","customer-a")
	created:=httptest.NewRecorder(); h.ServeHTTP(created,create)
	if created.Code!=http.StatusOK { t.Fatalf("create status=%d body=%s",created.Code,created.Body.String()) }
	var payload struct{ Order map[string]any `json:"order"` }; if err:=json.Unmarshal(created.Body.Bytes(),&payload); err!=nil { t.Fatal(err) }
	orderID,_:=payload.Order["id"].(string)
	wrong:=httptest.NewRequest(http.MethodPost,"/api/latati/order/"+orderID+"/status",bytes.NewBufferString(`{"status":"cancelled","thread":"customer-b"}`))
	wrong.Header.Set("Content-Type","application/json"); wrong.Header.Set("X-LaTati-Thread","customer-b")
	wrongRes:=httptest.NewRecorder(); h.ServeHTTP(wrongRes,wrong)
	if wrongRes.Code!=http.StatusUnauthorized { t.Fatalf("foreign thread cancellation status=%d",wrongRes.Code) }
	cancel:=httptest.NewRequest(http.MethodPost,"/api/latati/order/"+orderID+"/status",bytes.NewBufferString(`{"status":"cancelled","thread":"customer-a"}`))
	cancel.Header.Set("Content-Type","application/json"); cancel.Header.Set("X-LaTati-Thread","customer-a")
	cancelRes:=httptest.NewRecorder(); h.ServeHTTP(cancelRes,cancel)
	if cancelRes.Code!=http.StatusOK { t.Fatalf("customer cancellation status=%d body=%s",cancelRes.Code,cancelRes.Body.String()) }
	var cancelled struct{ OK bool `json:"ok"`; Order map[string]any `json:"order"` }; _=json.Unmarshal(cancelRes.Body.Bytes(),&cancelled)
	if !cancelled.OK || cancelled.Order["status"]!="cancelled" { t.Fatalf("missing updated order response: %s",cancelRes.Body.String()) }
	if store.Products["p-1"]["stock"]!=float64(2) { t.Fatalf("stock after cancellation=%v, want 2",store.Products["p-1"]["stock"]) }
}

func TestCORSRejectsDisallowedActualRequestsNotOnlyPreflight(t *testing.T) {
	t.Setenv("LATATI_ALLOWED_ORIGINS","https://shop.example")
	handler:=withCORS(http.HandlerFunc(func(w http.ResponseWriter,_ *http.Request){ w.WriteHeader(http.StatusOK) }))
	req:=httptest.NewRequest(http.MethodPost,"/api/latati/interest",bytes.NewBufferString(`{}`))
	req.Header.Set("Origin","https://attacker.example")
	res:=httptest.NewRecorder(); handler.ServeHTTP(res,req)
	if res.Code!=http.StatusForbidden { t.Fatalf("disallowed actual request status=%d, want 403",res.Code) }
}

func TestCORSAllowsSameOriginWithoutCrossOriginAllowlist(t *testing.T) {
	t.Setenv("LATATI_ALLOWED_ORIGINS","")
	handler:=withCORS(http.HandlerFunc(func(w http.ResponseWriter,_ *http.Request){ w.WriteHeader(http.StatusOK) }))
	req:=httptest.NewRequest(http.MethodPost,"http://shop.example/api/latati/order",bytes.NewBufferString(`{}`))
	req.Header.Set("Origin","http://shop.example")
	res:=httptest.NewRecorder(); handler.ServeHTTP(res,req)
	if res.Code!=http.StatusOK { t.Fatalf("same-origin request status=%d, want 200",res.Code) }
}
