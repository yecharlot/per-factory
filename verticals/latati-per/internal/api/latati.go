package api

import (
	"crypto/subtle"
	"encoding/json"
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
			list = append(list, p)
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
		p = s.Store.Products[id]
		return nil
	})
	if p == nil {
		http.Error(w, "not found", 404)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "product": p, "item": p})
}

func (s *Server) order(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", 400)
		return
	}
	thread := r.Header.Get("X-LaTati-Thread")
	id := "o-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	order := map[string]any{
		"id": id, "code": id, "status": "placed", "thread": thread,
		"created_at": time.Now().UTC().Format(time.RFC3339),
	}
	for k, v := range body {
		order[k] = v
	}
	// PER-ish: stock check + versioned product update
	err := s.Store.WithLock(func() error {
		pid, _ := order["product_id"].(string)
		if pid == "" {
			if items, ok := order["items"].([]any); ok && len(items) > 0 {
				if m, ok := items[0].(map[string]any); ok {
					pid, _ = m["product_id"].(string)
					if pid == "" {
						pid, _ = m["id"].(string)
					}
				}
			}
		}
		if pid != "" {
			p := s.Store.Products[pid]
			if p == nil {
				return errString("product not found")
			}
			stock := asFloat(p["stock"])
			qty := asFloat(order["qty"])
			if qty <= 0 {
				qty = 1
			}
			if stock < qty {
				return errString("insufficient stock")
			}
			// transition: reserve stock
			p["stock"] = stock - qty
			s.Store.Products[pid] = p
			s.Store.VerP[pid] = s.Store.VerP[pid] + 1
			order["product_id"] = pid
			order["qty"] = qty
		}
		s.Store.Orders[id] = order
		s.Store.VerO[id] = 1
		return s.Store.Save()
	})
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "order": order})
}

func (s *Server) orderByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/latati/order/")
	id = strings.Trim(id, "/")
	if r.Method == http.MethodGet {
		var o map[string]any
		_ = s.Store.WithLock(func() error { o = s.Store.Orders[id]; return nil })
		if o == nil {
			http.Error(w, "not found", 404)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "order": o})
		return
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		if !s.requireManager(w, r) { return }
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		err := s.Store.WithLock(func() error {
			o := s.Store.Orders[id]
			if o == nil {
				return errString("not found")
			}
			// status transitions only
			if st, ok := body["status"].(string); ok {
				cur, _ := o["status"].(string)
				if !allowedOrder(cur, st) {
					return errString("illegal status transition")
				}
				o["status"] = st
			}
			for k, v := range body {
				if k == "status" {
					continue
				}
				o[k] = v
			}
			s.Store.Orders[id] = o
			s.Store.VerO[id] = s.Store.VerO[id] + 1
			return s.Store.Save()
		})
		if err != nil {
			code := 400
			if err.Error() == "not found" {
				code = 404
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	http.Error(w, "method", 405)
}

func (s *Server) orders(w http.ResponseWriter, r *http.Request) {
	thread := r.URL.Query().Get("thread")
	if thread == "" && !s.requireManager(w, r) { return }
	var list []map[string]any
	_ = s.Store.WithLock(func() error {
		for _, o := range s.Store.Orders {
			if thread != "" {
				if t, _ := o["thread"].(string); t != thread {
					continue
				}
			}
			list = append(list, o)
		}
		return nil
	})
	if list == nil {
		list = []map[string]any{}
	}
	writeJSON(w, map[string]any{"ok": true, "orders": list, "items": list})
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
		for _,item:=range s.Store.Interests { if item["product_id"]==productID && item["thread"]==thread { duplicate=true; return nil } }
		item:=map[string]any{"id":"i-"+strconv.FormatInt(time.Now().UnixNano(),36),"product_id":productID,"thread":thread,"client_name":body["client_name"],"client_phone":body["client_phone"],"created_at":time.Now().UTC().Format(time.RFC3339),"seen":false}
		s.Store.Interests=append(s.Store.Interests,item)
		return s.Store.Save()
	})
	if err!=nil { http.Error(w,"could not persist interest",500); return }
	writeJSON(w,map[string]any{"ok":true,"duplicate":duplicate})
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	thread := r.Header.Get("X-LaTati-Thread")
	if thread == "" {
		thread = r.URL.Query().Get("thread")
	}
	if r.Method == http.MethodGet {
		var msgs []map[string]any
		_ = s.Store.WithLock(func() error {
			msgs = s.Store.Chats[thread]
			return nil
		})
		if msgs == nil {
			msgs = []map[string]any{}
		}
		writeJSON(w, map[string]any{"ok": true, "messages": msgs, "items": msgs})
		return
	}
	if r.Method == http.MethodPost {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msg := map[string]any{
			"id": "m-" + strconv.FormatInt(time.Now().UnixNano(), 36),
			"ts": time.Now().UTC().Format(time.RFC3339),
			"text": body["text"], "from": body["from"],
		}
		if err := s.Store.WithLock(func() error {
			s.Store.Chats[thread] = append(s.Store.Chats[thread], msg)
			return s.Store.Save()
		}); err != nil {
			http.Error(w, "could not persist message", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "message": msg})
		return
	}
	http.Error(w, "method", 405)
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
	if from == to {
		return true
	}
	legal := map[string][]string{
		"placed":    {"confirmed", "cancelled", "fulfilled"},
		"confirmed": {"fulfilled", "cancelled", "delivered"},
		"fulfilled": {"delivered"},
	}
	for _, x := range legal[from] {
		if x == to {
			return true
		}
	}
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
		origin := r.Header.Get("Origin")
		allowed := false
		if origin != "" {
			for _, candidate := range strings.Split(os.Getenv("LATATI_ALLOWED_ORIGINS"), ",") {
				if strings.TrimSpace(candidate) == origin {
					allowed = true
					break
				}
			}
			if !allowed {
				if r.Method == http.MethodOptions {
					http.Error(w, "origin not allowed", http.StatusForbidden)
					return
				}
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-LaTati-Thread, X-LaTati-Token")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			}
		}
		if r.Method == http.MethodOptions {
			if origin != "" && !allowed {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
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
