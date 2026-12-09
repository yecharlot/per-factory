package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	root, _ := os.Getwd()
	static := filepath.Join(root, "studio", "static")
	presets := map[string]string{
		"inventario.yaml":     filepath.Join(root, "specs", "inventario.yaml"),
		"landing-saas.yaml":   filepath.Join(root, "specs", "landing-saas.yaml"),
		"valesplus.yaml":      filepath.Join(root, "specs", "verticals", "valesplus.yaml"),
		"latati-catalog.yaml": filepath.Join(root, "specs", "verticals", "latati-catalog.yaml"),
		"nexo-home.yaml":      filepath.Join(root, "specs", "verticals", "nexo-home.yaml"),
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(static)))
	mux.HandleFunc("/presets/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/presets/")
		path, ok := presets[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, path)
	})
	mux.HandleFunc("/api/generate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		var body struct {
			YAML    string `json:"yaml"`
			OutName string `json:"outName"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if body.OutName == "" {
			body.OutName = "app"
		}
		safe := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				return r
			}
			if r >= 'A' && r <= 'Z' {
				return r + 32
			}
			return -1
		}, body.OutName)
		if safe == "" {
			safe = "app"
		}
		specDir := filepath.Join(root, "specs", "studio")
		_ = os.MkdirAll(specDir, 0o755)
		specPath := filepath.Join(specDir, safe+".yaml")
		if err := os.WriteFile(specPath, []byte(body.YAML), 0o644); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		out := filepath.Join(root, "output", safe)
		cmd := exec.Command("go", "run", "./cmd/per-factory", specPath, "-o", out)
		cmd.Dir = root
		b, err := cmd.CombinedOutput()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err != nil {
			w.WriteHeader(500)
			fmt.Fprintf(w, "generate failed: %v\n%s", err, string(b))
			return
		}
		fmt.Fprintf(w, "OK\n%s\noutput: %s\n", string(b), out)
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "7171"
	}
	fmt.Println("PER Factory Studio on http://127.0.0.1:" + port)
	http.ListenAndServe(":"+port, mux)
}
