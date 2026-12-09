package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)


const managerSessionTTL = 12 * time.Hour

// managerBackup exports the complete PER store only to an authenticated manager.
// A private temporary file ensures failures are reported before response headers
// or archive bytes are sent to the client.
func (s *Server) managerBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireManager(w, r) {
		return
	}
	file, err := os.CreateTemp("", "latati-per-backup-*.json")
	if err != nil {
		http.Error(w, "backup staging unavailable", http.StatusServiceUnavailable)
		return
	}
	defer func() {
		name := file.Name()
		_ = file.Close()
		_ = os.Remove(name)
	}()
	manifest, err := s.Store.ExportBackup(r.Context(), file)
	if err != nil {
		http.Error(w, "PER backup failed", http.StatusInternalServerError)
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "PER backup could not be read", http.StatusInternalServerError)
		return
	}
	filename := "latati-per-backup-" + time.Now().UTC().Format("20060102T150405Z") + ".json"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Set("X-PER-Backup-SHA256", manifest.SHA256)
	w.Header().Set("X-PER-Backup-Entries", strconv.Itoa(manifest.EntryCount))
	if _, err := io.Copy(w, file); err != nil {
		// The client may have disconnected after the response began.
		return
	}
}

func (s *Server) managerLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { http.Error(w, "method", http.StatusMethodNotAllowed); return }
	var body map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil { http.Error(w, "bad json", http.StatusBadRequest); return }
	expected := []byte(strings.TrimSpace(env("LATATI_ADMIN_PIN")))
	provided := []byte(strings.TrimSpace(fmt.Sprint(body["pin"])))
	if len(expected) == 0 || len(expected) != len(provided) || subtle.ConstantTimeCompare(expected, provided) != 1 {
		http.Error(w, "invalid credentials", http.StatusUnauthorized); return
	}
	token, err := issueManagerToken(time.Now().Add(managerSessionTTL))
	if err != nil { http.Error(w, "authentication unavailable", http.StatusServiceUnavailable); return }
	writeJSON(w, map[string]any{"ok": true, "token": token, "expires_in": int(managerSessionTTL.Seconds()), "profile": s.profileSnapshot()})
}

func env(key string) string { return strings.TrimSpace(os.Getenv(key)) }

func issueManagerToken(exp time.Time) (string, error) {
	key := []byte(env("LATATI_ADMIN_TOKEN"))
	if len(key) < 32 { return "", errors.New("LATATI_ADMIN_TOKEN must contain at least 32 characters") }
	payload := strconv.FormatInt(exp.Unix(), 10)
	mac := hmac.New(sha256.New, key); _, _ = mac.Write([]byte("latati-manager:"+payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func validManagerToken(token string) bool {
	key := []byte(env("LATATI_ADMIN_TOKEN")); if len(key) < 32 { return false }
	parts := strings.Split(token, "."); if len(parts) != 2 { return false }
	exp, err := strconv.ParseInt(parts[0], 10, 64); if err != nil || time.Now().Unix() >= exp { return false }
	got, err := base64.RawURLEncoding.DecodeString(parts[1]); if err != nil { return false }
	mac := hmac.New(sha256.New, key); _, _ = mac.Write([]byte("latati-manager:"+parts[0]))
	return hmac.Equal(got, mac.Sum(nil))
}

func (s *Server) managerProducts(w http.ResponseWriter, r *http.Request) {
	if !s.requireManager(w, r) { return }
	switch r.Method {
	case http.MethodGet:
		var items []map[string]any
		_ = s.Store.WithLock(func() error { for _, p := range s.Store.Products { items = append(items, cloneMap(p)) }; return nil })
		if items == nil { items = []map[string]any{} }
		writeJSON(w, map[string]any{"ok": true, "items": items})
	case http.MethodPost:
		var body map[string]any
		if err := decodeBody(w, r, &body, 1<<20); err != nil { http.Error(w, "bad json", 400); return }
		id, _ := body["id"].(string); if id == "" { id = "p-" + strconv.FormatInt(time.Now().UnixNano(), 36) }
		var saved map[string]any
		err := s.Store.WithLock(func() error {
			p := cloneMap(s.Store.Products[id]); if p == nil { p = map[string]any{"id": id, "status": "listed"} }
			for k,v := range body { if k != "id" { p[k] = v } }
			p["id"] = id; p["updated_at"] = time.Now().UTC().Format(time.RFC3339Nano)
			s.Store.Products[id] = p; s.Store.VerP[id]++
			if err:=s.Store.Save(); err!=nil { return err }; saved=cloneMap(p); return nil
		})
		if err != nil { http.Error(w, "could not persist product", 500); return }
		writeJSON(w, map[string]any{"ok": true, "item": saved})
	default: http.Error(w, "method", 405)
	}
}

func (s *Server) managerProductAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireManager(w,r) { return }
	rest := strings.TrimPrefix(r.URL.Path, "/api/latati/gestor/products/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 2 || parts[0] == "" { http.NotFound(w,r); return }
	id, action := parts[0], parts[1]
	if r.Method != http.MethodPost { http.Error(w,"POST only",405); return }
	err := s.Store.WithLock(func() error {
		p := s.Store.Products[id]; if p == nil { return errString("not found") }
		switch action {
		case "soldout": p["sold_out"] = true; p["status"] = "sold_out"
		case "restore": p["sold_out"] = false; p["status"] = "listed"
		case "delete": p["status"] = "archived"
		default: return errString("unknown action")
		}
		p["updated_at"] = time.Now().UTC().Format(time.RFC3339Nano); s.Store.VerP[id]++
		return s.Store.Save()
	})
	if err != nil { code:=400; if err.Error()=="not found" { code=404 }; http.Error(w,err.Error(),code); return }
	writeJSON(w,map[string]any{"ok":true})
}

func (s *Server) managerProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet { writeJSON(w,map[string]any{"ok":true,"profile":s.profileSnapshot()}); return }
	if r.Method != http.MethodPost { http.Error(w,"method",405); return }
	if !s.requireManager(w,r) { return }
	var body map[string]any
	if err:=decodeBody(w,r,&body,64<<10); err!=nil { http.Error(w,"bad json",400); return }
	err:=s.Store.WithLock(func() error { p:=cloneMap(body); p["updated_at"]=time.Now().UTC().Format(time.RFC3339Nano); s.Store.Profile=p; return s.Store.Save() })
	if err!=nil { http.Error(w,"could not persist profile",500); return }
	writeJSON(w,map[string]any{"ok":true,"profile":s.profileSnapshot()})
}

func (s *Server) profileSnapshot() map[string]any {
	var p map[string]any
	_ = s.Store.WithLock(func() error { p=cloneMap(s.Store.Profile); return nil })
	if p==nil { p=map[string]any{} }; return p
}

func (s *Server) managerInterests(w http.ResponseWriter, r *http.Request) {
	if r.Method==http.MethodGet {
		if !s.requireManager(w,r) { return }
		var items []map[string]any
		_ = s.Store.WithLock(func() error { for _,v:=range s.Store.Interests { items=append(items,cloneMap(v)) }; return nil })
		if items==nil { items=[]map[string]any{} }; writeJSON(w,map[string]any{"ok":true,"items":items}); return
	}
	if r.Method!=http.MethodPost { http.Error(w,"method",405); return }
	if !s.requireManager(w,r) { return }
	var body map[string]any; if err:=decodeBody(w,r,&body,16<<10); err!=nil { http.Error(w,"bad json",400); return }
	err:=s.Store.WithLock(func() error {
		switch {
		case body["clear_all"]==true: s.Store.Interests=[]map[string]any{}
		case body["clear_read"]==true:
			out:=s.Store.Interests[:0]; for _,v:=range s.Store.Interests { if v["seen"]!=true { out=append(out,v) } }; s.Store.Interests=out
		default:
			id,_:=body["id"].(string); found:=false
			for i,v:=range s.Store.Interests { if v["id"]==id && id!="" { found=true; if body["delete"]==true { s.Store.Interests=append(s.Store.Interests[:i],s.Store.Interests[i+1:]...) } else if body["seen"]==true { v["seen"]=true }; break } }
			if !found { return errString("interest not found") }
		}
		return s.Store.Save()
	})
	if err!=nil { http.Error(w,err.Error(),400); return }; writeJSON(w,map[string]any{"ok":true})
}

func (s *Server) managerOrdersSeen(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { http.Error(w,"POST only",405); return }; if !s.requireManager(w,r) { return }
	if err:=s.Store.WithLock(func() error { s.Store.OrdersSeen=true; return s.Store.Save() }); err!=nil { http.Error(w,"could not persist",500); return }
	writeJSON(w,map[string]any{"ok":true})
}

func (s *Server) managerThreads(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodGet { http.Error(w,"GET only",405); return }; if !s.requireManager(w,r) { return }
	type threadInfo struct { Thread string `json:"thread"`; Count int `json:"count"`; Last map[string]any `json:"last"` }
	items:=[]threadInfo{}
	_ = s.Store.WithLock(func() error { for id,msgs:=range s.Store.Chats { if len(msgs)>0 { items=append(items,threadInfo{Thread:id,Count:len(msgs),Last:cloneMap(msgs[len(msgs)-1])}) } }; return nil })
	writeJSON(w,map[string]any{"ok":true,"items":items})
}

func (s *Server) managerChatClear(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { http.Error(w,"POST only",405); return }; if !s.requireManager(w,r) { return }
	var body map[string]any; if err:=decodeBody(w,r,&body,8<<10); err!=nil { http.Error(w,"bad json",400); return }
	err:=s.Store.WithLock(func() error { if body["all"]==true { s.Store.Chats=map[string][]map[string]any{} } else if th,ok:=body["thread"].(string); ok && th!="" { delete(s.Store.Chats,th) } else { return errString("thread required") }; return s.Store.Save() })
	if err!=nil { http.Error(w,err.Error(),400); return }; writeJSON(w,map[string]any{"ok":true})
}

func (s *Server) managerReset(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { http.Error(w,"POST only",405); return }; if !s.requireManager(w,r) { return }
	var body map[string]any; if err:=decodeBody(w,r,&body,8<<10); err!=nil { http.Error(w,"bad json",400); return }
	if body["confirm"]!="RESET" { http.Error(w,"confirmation required",400); return }
	err:=s.Store.WithLock(func() error { s.Store.Orders=map[string]map[string]any{}; s.Store.VerO=map[string]uint64{}; s.Store.Chats=map[string][]map[string]any{}; s.Store.Interests=[]map[string]any{}; s.Store.OrdersSeen=false; return s.Store.Save() })
	if err!=nil { http.Error(w,"reset failed",500); return }; writeJSON(w,map[string]any{"ok":true})
}

func (s *Server) productPhoto(w http.ResponseWriter,r *http.Request) {
	id:=strings.Trim(path.Clean(strings.TrimPrefix(r.URL.Path,"/api/latati/photo/")),"/")
	var encoded string
	_ = s.Store.WithLock(func() error { encoded=s.Store.Photos[id]; return nil })
	if encoded=="" { http.NotFound(w,r); return }
	contentType:="image/jpeg"
	if parts:=strings.SplitN(encoded,";base64,",2); len(parts)==2 { contentType=parts[0]; encoded=parts[1] }
	data,err:=base64.StdEncoding.DecodeString(encoded); if err!=nil { http.Error(w,"invalid photo",500); return }
	w.Header().Set("Content-Type",contentType); w.Header().Set("Cache-Control","public, max-age=300"); _,_=w.Write(data)
}

func (s *Server) managerPhoto(w http.ResponseWriter,r *http.Request) {
	if !s.requireManager(w,r) { return }
	rest:=strings.TrimPrefix(r.URL.Path,"/api/latati/gestor/products/"); parts:=strings.Split(strings.Trim(rest,"/"),"/")
	if len(parts)!=2 || parts[1]!="photo" || r.Method!=http.MethodPost { http.Error(w,"method",405); return }
	id:=parts[0]; if id=="" { http.Error(w,"product required",400); return }
	if err:=r.ParseMultipartForm(8<<20); err!=nil { http.Error(w,"invalid upload",400); return }
	file,header,err:=r.FormFile("photo"); if err!=nil { http.Error(w,"photo required",400); return }; defer file.Close()
	if header.Size>6<<20 { http.Error(w,"photo too large",413); return }
	data,err:=io.ReadAll(io.LimitReader(file,6<<20+1)); if err!=nil || len(data)>6<<20 { http.Error(w,"invalid photo",400); return }
	detected:=http.DetectContentType(data); if !strings.HasPrefix(detected,"image/") { http.Error(w,"uploaded data is not a supported image",415); return }
	encoded:=detected+";base64,"+base64.StdEncoding.EncodeToString(data)
	err=s.Store.WithLock(func() error { if s.Store.Products[id]==nil { return errString("product not found") }; s.Store.Photos[id]=encoded; s.Store.Products[id]["photo"]=true; s.Store.Products[id]["updated_at"]=time.Now().UTC().Format(time.RFC3339Nano); s.Store.VerP[id]++; return s.Store.Save() })
	if err!=nil { http.Error(w,err.Error(),400); return }; writeJSON(w,map[string]any{"ok":true})
}

func (s *Server) requireManager(w http.ResponseWriter,r *http.Request) bool {
	token:=strings.TrimSpace(r.Header.Get("X-LaTati-Token")); if token=="" { token=strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")) }
	if validManagerToken(token) || validAdminToken(r) { return true }
	http.Error(w,"unauthenticated",http.StatusUnauthorized); return false
}

func decodeBody(w http.ResponseWriter,r *http.Request,dst any,max int64) error {
	return json.NewDecoder(http.MaxBytesReader(w,r.Body,max)).Decode(dst)
}
func cloneMap(src map[string]any) map[string]any {
	if src==nil { return nil }
	encoded,err:=json.Marshal(src); if err!=nil { dst:=make(map[string]any,len(src)); for k,v:=range src { dst[k]=v }; return dst }
	var dst map[string]any; if err:=json.Unmarshal(encoded,&dst); err!=nil { return nil }; return dst
}

func (s *Server) managerProductRouter(w http.ResponseWriter,r *http.Request) {
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path,"/"),"/photo") { s.managerPhoto(w,r); return }
	s.managerProductAction(w,r)
}

func (s *Server) events(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodGet { http.Error(w,"GET only",405); return }
	w.Header().Set("Content-Type","text/event-stream"); w.Header().Set("Cache-Control","no-cache"); w.Header().Set("Connection","keep-alive")
	flusher,ok:=w.(http.Flusher); if !ok { http.Error(w,"stream unsupported",500); return }
	send:=func(){ _,_=fmt.Fprint(w,"event: latati_hello\\ndata: {}\\n\\n"); flusher.Flush() }
	send()
	ticker:=time.NewTicker(15*time.Second); defer ticker.Stop()
	for { select { case <-r.Context().Done(): return; case <-ticker.C: send() } }
}
