package api

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/yecharlot/per-app-latati/internal/persist"
)

type Server struct {
	Store *persist.Store
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"status": "ok", "engine": "latati-per"})
	})
	// Latati-compatible facade
	mux.HandleFunc("/api/latati/catalog", s.catalog)
	mux.HandleFunc("/api/latati/product/", s.product)
	mux.HandleFunc("/api/latati/order", s.order)
	mux.HandleFunc("/api/latati/order/", s.orderByID)
	mux.HandleFunc("/api/latati/orders", s.orders)
	mux.HandleFunc("/api/latati/interest", s.interest)
	mux.HandleFunc("/api/latati/chat", s.chat)
	mux.HandleFunc("/api/latati/gestor/login", s.managerLogin)
	mux.HandleFunc("/api/latati/gestor/backup", s.managerBackup)
	mux.HandleFunc("/api/latati/gestor/products", s.managerProducts)
	mux.HandleFunc("/api/latati/gestor/products/", s.managerProductRouter)
	mux.HandleFunc("/api/latati/gestor/orders-seen", s.managerOrdersSeen)
	mux.HandleFunc("/api/latati/gestor/interests", s.managerInterests)
	mux.HandleFunc("/api/latati/threads", s.managerThreads)
	mux.HandleFunc("/api/latati/gestor/chat-clear", s.managerChatClear)
	mux.HandleFunc("/api/latati/profile", s.managerProfile)
	mux.HandleFunc("/api/latati/gestor/profile", s.managerProfile)
	mux.HandleFunc("/api/latati/gestor/reset", s.managerReset)
	mux.HandleFunc("/api/latati/photo/", s.productPhoto)
	mux.HandleFunc("/api/latati/events", s.events)
	// Admin/manager product write (PER-style transitions)
	mux.HandleFunc("/api/latati/admin/product", s.adminProduct)
	// static app
	fs := http.FileServer(http.Dir("web"))
	mux.Handle("/", fs)
	return withCORS(mux)
}

func (s *Server) catalog(w http.ResponseWriter, r *http.Request) {
	var list []map[string]any
	_ = s.Store.WithLock(func() error {
		for _, p := range s.Store.Products {
			if st, _ := p["status"].(string); st == "archived" {
				continue
			}
			list = append(list, cloneMap(p))
		}
		return nil
	})
	if list == nil {
		list = []map[string]any{}
	}
	writeJSON(w, map[string]any{"ok": true, "items": list, "products": list})
}

func (s *Server) product(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/latati/product/")
	id = strings.Trim(id, "/")
	var p map[string]any
	_ = s.Store.WithLock(func() error {
		p = cloneMap(s.Store.Products[id])
		return nil
	})
	if p == nil {
		http.Error(w, "not found", 404)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "product": p, "item": p})
}

func (s *Server) order(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "POST only", 405); return }
	var body map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w,r.Body,64<<10)).Decode(&body); err != nil { http.Error(w,"bad json",400); return }
	thread,_:=body["thread"].(string); if thread=="" { thread=r.Header.Get("X-LaTati-Thread") }
	if thread=="" { http.Error(w,"thread required",400); return }
	name,_:=body["client_name"].(string); phone,_:=body["client_phone"].(string)
	if strings.TrimSpace(name)=="" { http.Error(w,"client_name required",400); return }
	digits:=strings.Map(func(ch rune) rune { if ch>='0' && ch<='9' { return ch }; return -1 },phone)
	if len(digits)<6 { http.Error(w,"valid client_phone required",400); return }
	deliveryType,_:=body["delivery_type"].(string); if deliveryType=="" { deliveryType="pickup" }
	if deliveryType!="pickup" && deliveryType!="delivery" { http.Error(w,"invalid delivery_type",400); return }
	address,_:=body["delivery_address"].(string)
	if deliveryType=="delivery" && strings.TrimSpace(address)=="" { http.Error(w,"delivery_address required",400); return }
	rawItems,ok:=body["items"].([]any)
	if !ok || len(rawItems)==0 {
		pid,_:=body["product_id"].(string)
		if pid=="" { http.Error(w,"order items required",400); return }
		rawItems=[]any{map[string]any{"product_id":pid,"qty":body["qty"]}}
	}
	if len(rawItems)>50 { http.Error(w,"too many order lines",400); return }
	id:="o-"+strconv.FormatInt(time.Now().UnixNano(),36)
	order:=map[string]any{"id":id,"code":id,"status":"requested","thread":thread,"created_at":time.Now().UTC().Format(time.RFC3339),"ts":time.Now().UTC().Format(time.RFC3339)}
	for _,key:=range []string{"client_name","client_phone","note","delivery_address","delivery_note","preferred_time"} { if v,exists:=body[key]; exists { order[key]=v } }; order["delivery_type"]=deliveryType
	err:=s.Store.WithLock(func() error {
		lines:=make([]map[string]any,0,len(rawItems)); total:=float64(0); currency:=""
		for _,raw:=range rawItems {
			item,ok:=raw.(map[string]any); if !ok { return errString("invalid order line") }
			pid,_:=item["product_id"].(string); if pid=="" { pid,_=item["id"].(string) }
			if pid=="" { return errString("product_id required") }
			qty:=asFloat(item["qty"]); if qty==0 { qty=1 }
			if qty<1 || qty>99 || qty!=float64(int(qty)) { return errString("invalid quantity") }
			p:=s.Store.Products[pid]; if p==nil { return errString("product not found: "+pid) }
			status,_:=p["status"].(string)
			if status=="archived" || p["sold_out"]==true || p["sold"]==true { return errString("product unavailable: "+pid) }
			mode,_:=p["delivery_mode"].(string)
			if mode=="delivery" && deliveryType!="delivery" { return errString("product requires delivery: "+pid) }
			if mode=="pickup" && deliveryType!="pickup" { return errString("product requires pickup: "+pid) }
			price:=asFloat(p["price"]); if p["price_pending"]==true || price<=0 { return errString("product price unavailable: "+pid) }
			cur,_:=p["currency"].(string); if cur=="" { cur="CUP" }
			if currency!="" && currency!=cur { return errString("mixed currencies are not supported in one order") }; currency=cur
			if stockRaw,tracked:=p["stock"]; tracked {
				stock:=asFloat(stockRaw); if stock<qty { return errString("insufficient stock: "+pid) }
				p["stock"]=stock-qty; s.Store.Products[pid]=p; s.Store.VerP[pid]++
			}
			line:=map[string]any{"id":pid,"product_id":pid,"title":p["title"],"price":price,"currency":cur,"qty":qty,"photo":p["photo"]}
			lines=append(lines,line); total+=price*qty
		}
		order["items"]=lines; order["lines"]=lines; order["total"]=total; order["currency"]=currency
		s.Store.Orders[id]=order; s.Store.VerO[id]=1
		return s.Store.Save()
	})
	if err!=nil { http.Error(w,err.Error(),400); return }
	order=cloneMap(order)
	writeJSON(w,map[string]any{"ok":true,"order":order})
}
func (s *Server) orderByID(w http.ResponseWriter, r *http.Request) {
	rest:=strings.Trim(strings.TrimPrefix(r.URL.Path,"/api/latati/order/"),"/")
	parts:=strings.Split(rest,"/"); id:=parts[0]; action:=""
	if len(parts)>1 { action=parts[1] }
	if id=="" { http.NotFound(w,r); return }
	if r.Method==http.MethodGet && action=="" {
		var o map[string]any
		_ = s.Store.WithLock(func() error { o=s.Store.Orders[id]; return nil })
		if o==nil || o["hidden"]==true { http.NotFound(w,r); return }
		thread:=r.URL.Query().Get("thread")
		if thread=="" || thread!=fmt.Sprint(o["thread"]) { if !s.requireManager(w,r) { return } }
		writeJSON(w,map[string]any{"ok":true,"order":o}); return
	}
	if r.Method!=http.MethodPost && r.Method!=http.MethodPatch { http.Error(w,"method",405); return }
	var body map[string]any
	if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)).Decode(&body); err!=nil { http.Error(w,"bad json",400); return }
	manager:=validManagerToken(strings.TrimSpace(r.Header.Get("X-LaTati-Token"))) || validAdminToken(r)
	if !manager {
		target,_:=body["status"].(string); thread:=r.Header.Get("X-LaTati-Thread"); if thread=="" { thread,_=body["thread"].(string) }
		allowed:=false
		_ = s.Store.WithLock(func() error { o:=s.Store.Orders[id]; allowed=action=="status" && target=="cancelled" && o!=nil && o["hidden"]!=true && o["status"]=="requested" && thread!="" && thread==fmt.Sprint(o["thread"]); return nil })
		if !allowed { http.Error(w,"unauthenticated",http.StatusUnauthorized); return }
	}
	var updated map[string]any
	err:=s.Store.WithLock(func() error {
		o:=s.Store.Orders[id]; if o==nil || o["hidden"]==true { return errString("not found") }
		switch action {
		case "delete":
			if !manager { return errString("unauthenticated") }; o["hidden"]=true
		case "", "status":
			target,ok:=body["status"].(string); if !ok { return errString("status required") }
			if target=="confirm" { target="pending" }
			current,_:=o["status"].(string); if !allowedOrder(current,target) { return errString("illegal status transition") }
			if target=="cancelled" && o["stock_released"]!=true {
				if lines,ok:=o["lines"].([]map[string]any); ok {
					for _,line:=range lines { pid,_:=line["product_id"].(string); if p:=s.Store.Products[pid]; p!=nil { if _,tracked:=p["stock"]; tracked { p["stock"]=asFloat(p["stock"])+asFloat(line["qty"]); s.Store.VerP[pid]++ } } }
				} else if lines,ok:=o["lines"].([]any); ok {
					for _,raw:=range lines { if line,ok:=raw.(map[string]any); ok { pid,_:=line["product_id"].(string); if p:=s.Store.Products[pid]; p!=nil { if _,tracked:=p["stock"]; tracked { p["stock"]=asFloat(p["stock"])+asFloat(line["qty"]); s.Store.VerP[pid]++ } } } }
				}
				o["stock_released"]=true
			}
			o["status"]=target
			if reason,ok:=body["reason"].(string); ok && target=="cancelled" { o["cancel_reason"]=reason }
		default: return errString("unknown order action")
		}
		s.Store.Orders[id]=o; s.Store.VerO[id]++; updated=cloneMap(o)
		return s.Store.Save()
	})
	if err!=nil { code:=400; if err.Error()=="not found" { code=404 }; if err.Error()=="unauthenticated" { code=401 }; http.Error(w,err.Error(),code); return }
	writeJSON(w,map[string]any{"ok":true,"order":updated})
}
func (s *Server) orders(w http.ResponseWriter, r *http.Request) {
	if r.Method!=http.MethodGet { http.Error(w,"GET only",405); return }
	thread:=r.URL.Query().Get("thread")
	if thread=="" && !s.requireManager(w,r) { return }
	var list []map[string]any
	_ = s.Store.WithLock(func() error {
		for _,o:=range s.Store.Orders {
			if o["hidden"]==true { continue }
			if thread!="" { if t,_:=o["thread"].(string); t!=thread { continue } }
			list=append(list,cloneMap(o))
		}
		return nil
	})
	if list==nil { list=[]map[string]any{} }
	writeJSON(w,map[string]any{"ok":true,"orders":list,"items":list})
}
func (s *Server) interest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "POST", 405); return }
	var body map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)).Decode(&body); err != nil { http.Error(w,"bad json",400); return }
	productID,_:=body["product_id"].(string); thread,_:=body["thread"].(string)
	if thread=="" { thread=r.Header.Get("X-LaTati-Thread") }
	if productID=="" || thread=="" { http.Error(w,"product_id and thread required",400); return }
	duplicate:=false
	err:=s.Store.WithLock(func() error {
		product:=s.Store.Products[productID]
		if product==nil || product["status"]=="archived" { return errString("product not found") }
		if asFloat(product["price"])>0 && product["price_pending"]!=true { return errString("product is already available to order") }
		for _,item:=range s.Store.Interests { if item["product_id"]==productID && item["thread"]==thread { duplicate=true; return nil } }
		item:=map[string]any{"id":"i-"+strconv.FormatInt(time.Now().UnixNano(),36),"product_id":productID,"thread":thread,"client_name":body["client_name"],"client_phone":body["client_phone"],"created_at":time.Now().UTC().Format(time.RFC3339),"seen":false}
		s.Store.Interests=append(s.Store.Interests,item)
		return s.Store.Save()
	})
	if err!=nil { http.Error(w,"could not persist interest",500); return }
	writeJSON(w,map[string]any{"ok":true,"duplicate":duplicate})
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	thread:=r.Header.Get("X-LaTati-Thread"); if thread=="" { thread=r.URL.Query().Get("thread") }
	if thread=="" || len(thread)>128 { http.Error(w,"valid thread required",400); return }
	if r.Method==http.MethodGet {
		var msgs []map[string]any
		_ = s.Store.WithLock(func() error { msgs=make([]map[string]any,0,len(s.Store.Chats[thread])); for _,m:=range s.Store.Chats[thread] { msgs=append(msgs,cloneMap(m)) }; return nil })
		if msgs==nil { msgs=[]map[string]any{} }
		writeJSON(w,map[string]any{"ok":true,"messages":msgs,"items":msgs}); return
	}
	if r.Method==http.MethodPost {
		var body map[string]any
		if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)).Decode(&body); err!=nil { http.Error(w,"bad json",400); return }
		text,_:=body["text"].(string); text=strings.TrimSpace(text)
		if text=="" || len(text)>2000 { http.Error(w,"message must contain 1-2000 characters",400); return }
		manager:=validManagerToken(strings.TrimSpace(r.Header.Get("X-LaTati-Token"))) || validAdminToken(r)
		from:="client"
		if manager { from="gestor" } else if requested,_:=body["from"].(string); requested=="gestor" { http.Error(w,"unauthenticated",http.StatusUnauthorized); return }
		msg:=map[string]any{"id":"m-"+strconv.FormatInt(time.Now().UnixNano(),36),"ts":time.Now().UTC().Format(time.RFC3339),"text":text,"from":from}
		if name,ok:=body["client_name"].(string); ok && from=="client" { msg["client_name"]=name }
		if phone,ok:=body["client_phone"].(string); ok && from=="client" { msg["client_phone"]=phone }
		if err:=s.Store.WithLock(func() error { s.Store.Chats[thread]=append(s.Store.Chats[thread],msg); return s.Store.Save() }); err!=nil { http.Error(w,"could not persist message",500); return }
		writeJSON(w,map[string]any{"ok":true,"message":msg}); return
	}
	http.Error(w,"method",405)
}
func (s *Server) adminProduct(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", 405)
		return
	}
	// Require a server-side secret; a Bearer prefix alone is not authentication.
	if !validAdminToken(r) {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", 400)
		return
	}
	id, _ := body["id"].(string)
	if id == "" {
		id = "p-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	if err := s.Store.WithLock(func() error {
		cur := s.Store.Products[id]
		if cur == nil {
			cur = map[string]any{"id": id, "status": "listed"}
		}
		for k, v := range body {
			cur[k] = v
		}
		cur["id"] = id
		s.Store.Products[id] = cur
		s.Store.VerP[id] = s.Store.VerP[id] + 1
		return s.Store.Save()
	}); err != nil {
		http.Error(w, "could not persist product", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "id": id})
}

func allowedOrder(from, to string) bool {
	if from==to { return true }
	legal:=map[string][]string{
		"requested":{"pending","cancelled"},
		"pending":{"ready","delivered","cancelled"},
		"ready":{"delivered","cancelled"},
	}
	for _,next:=range legal[from] { if next==to { return true } }
	return false
}
func asFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	default:
		return 0
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin:=r.Header.Get("Origin")
		allowed:=false
		if origin!="" {
			for _,candidate:=range strings.Split(os.Getenv("LATATI_ALLOWED_ORIGINS"),",") {
				if strings.TrimSpace(candidate)==origin { allowed=true; break }
			}
			scheme:="http"
			if r.TLS!=nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"),"https") { scheme="https" }
			sameOrigin:=origin==scheme+"://"+r.Host
			if !allowed && !sameOrigin { http.Error(w,"origin not allowed",http.StatusForbidden); return }
			if allowed || sameOrigin {
				w.Header().Set("Access-Control-Allow-Origin",origin)
				w.Header().Add("Vary","Origin")
				w.Header().Set("Access-Control-Allow-Headers","Content-Type, Authorization, X-LaTati-Thread, X-LaTati-Token")
				w.Header().Set("Access-Control-Allow-Methods","GET, POST, PATCH, DELETE, OPTIONS")
			}
		}
		if r.Method==http.MethodOptions { w.WriteHeader(http.StatusNoContent); return }
		next.ServeHTTP(w,r)
	})
}
func validAdminToken(r *http.Request) bool {
	expected := os.Getenv("LATATI_ADMIN_TOKEN")
	if expected == "" {
		return false
	}
	provided := strings.TrimSpace(r.Header.Get("X-LaTati-Token"))
	if provided == "" {
		authorization := r.Header.Get("Authorization")
		if strings.HasPrefix(authorization, "Bearer ") {
			provided = strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
		}
	}
	if validManagerToken(provided) { return true }
	if provided == "" || len(provided) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}
