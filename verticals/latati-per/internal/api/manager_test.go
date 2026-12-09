package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"mime/multipart"
	"testing"

	"github.com/yecharlot/per-app-latati/internal/persist"
)

func managerTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	t.Setenv("LATATI_ADMIN_TOKEN", "0123456789abcdef0123456789abcdef")
	t.Setenv("LATATI_ADMIN_PIN", "4321")
	t.Setenv("PER_STORE_DIR", t.TempDir()+"/shop")
	store, err := persist.New()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ if err:=store.Close(); err!=nil { t.Error(err) } })
	s := &Server{Store:store}
	return s,s.Handler()
}

func requestJSON(t *testing.T,h http.Handler,method,path,body,token string) *httptest.ResponseRecorder {
	t.Helper()
	req:=httptest.NewRequest(method,path,bytes.NewBufferString(body))
	if body!="" { req.Header.Set("Content-Type","application/json") }
	if token!="" { req.Header.Set("X-LaTati-Token",token) }
	res:=httptest.NewRecorder(); h.ServeHTTP(res,req); return res
}

func loginManager(t *testing.T,h http.Handler) string {
	t.Helper()
	res:=requestJSON(t,h,http.MethodPost,"/api/latati/gestor/login",`{"pin":"4321"}`,"")
	if res.Code!=http.StatusOK { t.Fatalf("login status=%d body=%s",res.Code,res.Body.String()) }
	var payload struct { Token string `json:"token"`; OK bool `json:"ok"` }
	if err:=json.Unmarshal(res.Body.Bytes(),&payload); err!=nil { t.Fatal(err) }
	if !payload.OK || payload.Token=="" { t.Fatalf("invalid login response: %s",res.Body.String()) }
	return payload.Token
}

func TestManagerSessionAndProductLifecyclePersistThroughPER(t *testing.T) {
	s,h:=managerTestServer(t); token:=loginManager(t,h)
	created:=requestJSON(t,h,http.MethodPost,"/api/latati/gestor/products",`{"title":"Pan","price":25,"stock":4}`,token)
	if created.Code!=http.StatusOK { t.Fatalf("create status=%d body=%s",created.Code,created.Body.String()) }
	var payload struct { Item map[string]any `json:"item"` }
	if err:=json.Unmarshal(created.Body.Bytes(),&payload); err!=nil { t.Fatal(err) }
	id,_:=payload.Item["id"].(string); if id=="" { t.Fatal("product id missing") }
	sold:=requestJSON(t,h,http.MethodPost,"/api/latati/gestor/products/"+id+"/soldout","{}",token)
	if sold.Code!=http.StatusOK { t.Fatalf("soldout status=%d body=%s",sold.Code,sold.Body.String()) }
	if s.Store.Products[id]["sold_out"]!=true { t.Fatal("sold-out state not applied") }
	unauth:=requestJSON(t,h,http.MethodGet,"/api/latati/gestor/products","","invalid")
	if unauth.Code!=http.StatusUnauthorized { t.Fatalf("invalid session status=%d",unauth.Code) }
}

func TestInterestIsPersistedAndDeduplicatedByThreadAndProduct(t *testing.T) {
	s,h:=managerTestServer(t)
	s.Store.Products["p-1"]=map[string]any{"id":"p-1","title":"Precio pendiente","price_pending":true}
	if err:=s.Store.Save(); err!=nil { t.Fatal(err) }
	for i:=0;i<2;i++ {
		req:=httptest.NewRequest(http.MethodPost,"/api/latati/interest",bytes.NewBufferString(`{"product_id":"p-1","thread":"thread-1","client_name":"Ana"}`))
		req.Header.Set("Content-Type","application/json")
		res:=httptest.NewRecorder(); h.ServeHTTP(res,req)
		if res.Code!=http.StatusOK { t.Fatalf("interest status=%d body=%s",res.Code,res.Body.String()) }
		var payload map[string]any; _=json.Unmarshal(res.Body.Bytes(),&payload)
		if i==0 && payload["duplicate"]!=false { t.Fatalf("first interest marked duplicate: %v",payload) }
		if i==1 && payload["duplicate"]!=true { t.Fatalf("second interest not deduplicated: %v",payload) }
	}
	token:=loginManager(t,h)
	res:=requestJSON(t,h,http.MethodGet,"/api/latati/gestor/interests","",token)
	var payload struct { Items []map[string]any `json:"items"` }
	if err:=json.Unmarshal(res.Body.Bytes(),&payload); err!=nil { t.Fatal(err) }
	if len(payload.Items)!=1 { t.Fatalf("interests=%d, want 1",len(payload.Items)) }
}

func TestManagerProfileAndResetRequireSessionAndConfirmation(t *testing.T) {
	_,h:=managerTestServer(t); token:=loginManager(t,h)
	profile:=requestJSON(t,h,http.MethodPost,"/api/latati/gestor/profile",`{"name":"La Tati","whatsapp":"123"}`,token)
	if profile.Code!=http.StatusOK { t.Fatalf("profile status=%d body=%s",profile.Code,profile.Body.String()) }
	bad:=requestJSON(t,h,http.MethodPost,"/api/latati/gestor/reset",`{"confirm":"NO"}`,token)
	if bad.Code!=http.StatusBadRequest { t.Fatalf("bad reset status=%d",bad.Code) }
	good:=requestJSON(t,h,http.MethodPost,"/api/latati/gestor/reset",`{"confirm":"RESET","keep_products":true,"keep_profile":true}`,token)
	if good.Code!=http.StatusOK { t.Fatalf("reset status=%d body=%s",good.Code,good.Body.String()) }
}

func TestGlobalOrderAdministrationRequiresManagerSession(t *testing.T) {
	s,h:=managerTestServer(t)
	s.Store.Orders["o-1"]=map[string]any{"id":"o-1","status":"requested","thread":"customer-1"}
	if err:=s.Store.Save(); err!=nil { t.Fatal(err) }
	unauth:=requestJSON(t,h,http.MethodPost,"/api/latati/order/o-1",`{"status":"confirm"}`,"")
	if unauth.Code!=http.StatusUnauthorized { t.Fatalf("unauthenticated order update status=%d",unauth.Code) }
	listUnauth:=requestJSON(t,h,http.MethodGet,"/api/latati/orders","","")
	if listUnauth.Code!=http.StatusUnauthorized { t.Fatalf("unauthenticated global order list status=%d",listUnauth.Code) }
	token:=loginManager(t,h)
	updated:=requestJSON(t,h,http.MethodPost,"/api/latati/order/o-1/status",`{"status":"confirm"}`,token)
	if updated.Code!=http.StatusOK { t.Fatalf("manager order update status=%d body=%s",updated.Code,updated.Body.String()) }
	list:=requestJSON(t,h,http.MethodGet,"/api/latati/orders","",token)
	if list.Code!=http.StatusOK { t.Fatalf("manager global order list status=%d",list.Code) }
	customer:=requestJSON(t,h,http.MethodGet,"/api/latati/orders?thread=customer-1","","")
	if customer.Code!=http.StatusOK { t.Fatalf("customer thread order lookup status=%d",customer.Code) }
}

func TestManagerPhotoUploadIsPersistedAndServedWithDetectedType(t *testing.T) {
	_,h:=managerTestServer(t); token:=loginManager(t,h)
	created:=requestJSON(t,h,http.MethodPost,"/api/latati/gestor/products",`{"id":"p-photo","title":"Foto","price":1}`,token)
	if created.Code!=http.StatusOK { t.Fatalf("product create status=%d",created.Code) }
	var body bytes.Buffer; writer:=multipart.NewWriter(&body)
	part,err:=writer.CreateFormFile("photo","test.jpg"); if err!=nil { t.Fatal(err) }
	imageBytes:=[]byte{0xff,0xd8,0xff,0xe0,0x00,0x10,'J','F','I','F',0x00}
	if _,err:=part.Write(imageBytes); err!=nil { t.Fatal(err) }
	if err:=writer.Close(); err!=nil { t.Fatal(err) }
	req:=httptest.NewRequest(http.MethodPost,"/api/latati/gestor/products/p-photo/photo",&body)
	req.Header.Set("Content-Type",writer.FormDataContentType()); req.Header.Set("X-LaTati-Token",token)
	res:=httptest.NewRecorder(); h.ServeHTTP(res,req)
	if res.Code!=http.StatusOK { t.Fatalf("photo upload status=%d body=%s",res.Code,res.Body.String()) }
	get:=httptest.NewRequest(http.MethodGet,"/api/latati/photo/p-photo",nil)
	getRes:=httptest.NewRecorder(); h.ServeHTTP(getRes,get)
	if getRes.Code!=http.StatusOK { t.Fatalf("photo read status=%d body=%s",getRes.Code,getRes.Body.String()) }
	if getRes.Header().Get("Content-Type")!="image/jpeg" { t.Fatalf("photo content type=%q",getRes.Header().Get("Content-Type")) }
	if !bytes.Equal(getRes.Body.Bytes(),imageBytes) { t.Fatal("served photo bytes differ from uploaded bytes") }
}

func TestChatCannotForgeManagerIdentity(t *testing.T) {
	s,h:=managerTestServer(t)
	req:=httptest.NewRequest(http.MethodPost,"/api/latati/chat",bytes.NewBufferString(`{"thread":"th-1","from":"gestor","text":"spoof"}`))
	req.Header.Set("Content-Type","application/json"); req.Header.Set("X-LaTati-Thread","th-1")
	res:=httptest.NewRecorder(); h.ServeHTTP(res,req)
	if res.Code!=http.StatusUnauthorized { t.Fatalf("forged manager message status=%d",res.Code) }
	if len(s.Store.Chats["th-1"])!=0 { t.Fatal("forged manager message was persisted") }
	token:=loginManager(t,h)
	managerReq:=httptest.NewRequest(http.MethodPost,"/api/latati/chat",bytes.NewBufferString(`{"thread":"th-1","from":"gestor","text":"respuesta"}`))
	managerReq.Header.Set("Content-Type","application/json"); managerReq.Header.Set("X-LaTati-Thread","th-1"); managerReq.Header.Set("X-LaTati-Token",token)
	managerRes:=httptest.NewRecorder(); h.ServeHTTP(managerRes,managerReq)
	if managerRes.Code!=http.StatusOK { t.Fatalf("manager chat status=%d body=%s",managerRes.Code,managerRes.Body.String()) }
	if got:=s.Store.Chats["th-1"][0]["from"]; got!="gestor" { t.Fatalf("manager sender=%v, want gestor",got) }
}


func TestManagerBackupRequiresSessionAndExportsPERArchive(t *testing.T) {
	_, h := managerTestServer(t)
	unauthorized := requestJSON(t, h, http.MethodGet, "/api/latati/gestor/backup", "", "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized backup status=%d", unauthorized.Code)
	}

	token := loginManager(t, h)
	created := requestJSON(t, h, http.MethodPost, "/api/latati/gestor/products", `{"id":"backup-product","title":"Producto de backup","stock":3}`, token)
	if created.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/latati/gestor/backup", nil)
	req.Header.Set("X-LaTati-Token", token)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("backup status=%d body=%s", res.Code, res.Body.String())
	}
	if got := res.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("backup content type=%q", got)
	}
	if got := res.Header().Get("Cache-Control"); got != "no-store, private" {
		t.Fatalf("backup cache control=%q", got)
	}
	if res.Header().Get("X-PER-Backup-SHA256") == "" || res.Header().Get("X-PER-Backup-Entries") == "" {
		t.Fatal("backup manifest headers are missing")
	}
	if !strings.Contains(res.Header().Get("Content-Disposition"), "latati-per-backup-") {
		t.Fatalf("backup disposition=%q", res.Header().Get("Content-Disposition"))
	}
	if !json.Valid(res.Body.Bytes()) {
		t.Fatal("backup response is not valid JSON archive")
	}
}
