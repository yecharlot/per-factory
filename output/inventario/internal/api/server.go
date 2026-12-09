package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"context"
)

type Domain interface {
	Read(ctx context.Context, id string) (map[string]string, uint64)
	// dynamic transitions dispatched in handlers via typed wrappers registered below
}

type TransitionFunc func(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error)

type Server struct {
	Read             map[string]func(ctx context.Context, id string) (map[string]string, uint64)
	Tx               map[string]TransitionFunc // key: entity/transitionLower
	ActorFromRequest func(*http.Request) (string, error)
}

type proposeBody struct {
	ExpectedVersion uint64            `json:"expected_version"`
	Payload         map[string]string `json:"payload"`
	TransitionID    string            `json:"transition_id"`
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "engine": "per-factory"})
	})
	mux.HandleFunc("/api/", s.api)
	return withCORS(mux)
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		http.Error(w, "bad path", 400)
		return
	}
	entity, id := parts[0], parts[1]
	if r.Method == http.MethodGet && len(parts) == 2 {
		rd := s.Read[entity]
		if rd == nil {
			http.Error(w, "unknown entity", 404)
			return
		}
		data, ver := rd(r.Context(), id)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "version": ver, "data": data})
		return
	}
	if r.Method == http.MethodPost && len(parts) == 3 {
		actor, err := s.ActorFromRequest(r)
		if err != nil {
			http.Error(w, "unauthenticated", 401)
			return
		}
		key := entity + "/" + strings.ToLower(parts[2])
		fn := s.Tx[key]
		if fn == nil {
			http.Error(w, "unknown transition", 404)
			return
		}
		var body proposeBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		if body.Payload == nil {
			body.Payload = map[string]string{}
		}
		ver, err := fn(r.Context(), id, actor, body.ExpectedVersion, body.Payload)
		if err != nil {
			msg := err.Error()
			code := 400
			if msg == "unauthorized" {
				code = 403
			} else if msg == "stale version" {
				code = 409
			} else if msg == "unauthenticated" {
				code = 401
			}
			http.Error(w, msg, code)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": ver})
		return
	}
	http.Error(w, "method", 405)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}
