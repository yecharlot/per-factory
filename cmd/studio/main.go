package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	root, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	static := filepath.Join(root, "studio", "static")
	presets := map[string]string{
		"inventario.yaml":       filepath.Join(root, "specs", "inventario.yaml"),
		"landing-saas.yaml":     filepath.Join(root, "specs", "landing-saas.yaml"),
		"valesplus.yaml":        filepath.Join(root, "specs", "verticals", "valesplus.yaml"),
		"latati-catalog.yaml":   filepath.Join(root, "specs", "verticals", "latati-catalog.yaml"),
		"nexo-home.yaml":        filepath.Join(root, "specs", "verticals", "nexo-home.yaml"),
		"pagos-campo.yaml":      filepath.Join(root, "specs", "pagos-campo.yaml"),
		"ventasplus.yaml":       filepath.Join(root, "specs", "verticals", "ventasplus.yaml"),
		"vero-identity.yaml":    filepath.Join(root, "specs", "verticals", "vero-identity.yaml"),
		"wallet-light.yaml":     filepath.Join(root, "specs", "verticals", "wallet-light.yaml"),
		"pulso-cubano.yaml":     filepath.Join(root, "specs", "verticals", "pulso-cubano.yaml"),
		"alset-sales-hub.yaml":  filepath.Join(root, "specs", "verticals", "alset-sales-hub.yaml"),
		"alset-streaming-hub.yaml": filepath.Join(root, "specs", "verticals", "alset-streaming-hub.yaml"),
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.FileServer(http.Dir(static)).ServeHTTP(w, r)
	}))
	mux.HandleFunc("/presets/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/presets/")
		path, ok := presets[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, path)
	})

	mux.HandleFunc("/api/apps", func(w http.ResponseWriter, r *http.Request) {
		outDir := filepath.Join(root, "output")
		entries, _ := os.ReadDir(outDir)
		type appInfo struct {
			Name       string `json:"name"`
			HasServer  bool   `json:"has_server"`
			HasWeb     bool   `json:"has_web"`
			HasRender  bool   `json:"has_render"`
			Module     string `json:"module"`
			DeployURL  string `json:"deploy_url,omitempty"`
			ServiceID  string `json:"service_id,omitempty"`
		}
		// load deploy map
		deployMap := loadDeployMap(root)
		var apps []appInfo
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			base := filepath.Join(outDir, name)
			info := appInfo{Name: name}
			if _, err := os.Stat(filepath.Join(base, "cmd", "server", "main.go")); err == nil {
				info.HasServer = true
			}
			if _, err := os.Stat(filepath.Join(base, "web", "index.html")); err == nil {
				info.HasWeb = true
			}
			if _, err := os.Stat(filepath.Join(base, "render.yaml")); err == nil {
				info.HasRender = true
			}
			if b, err := os.ReadFile(filepath.Join(base, "go.mod")); err == nil {
				for _, line := range strings.Split(string(b), "\n") {
					if strings.HasPrefix(line, "module ") {
						info.Module = strings.TrimSpace(strings.TrimPrefix(line, "module "))
					}
				}
			}
			if d, ok := deployMap[name]; ok {
				info.DeployURL = d.URL
				info.ServiceID = d.ServiceID
			}
			apps = append(apps, info)
		}
		writeJSON(w, apps)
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
		safe := sanitize(body.OutName)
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

	mux.HandleFunc("/api/generate-preset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		var body struct {
			Preset string `json:"preset"`
			Name   string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		path, ok := presets[body.Preset]
		if !ok {
			// try with .yaml
			path, ok = presets[body.Preset+".yaml"]
		}
		if !ok {
			http.Error(w, "unknown preset", 404)
			return
		}
		outName := sanitize(body.Name)
		if outName == "" {
			outName = strings.TrimSuffix(body.Preset, ".yaml")
			outName = sanitize(outName)
		}
		out := filepath.Join(root, "output", outName)
		cmd := exec.Command("go", "run", "./cmd/per-factory", path, "-o", out)
		cmd.Dir = root
		b, err := cmd.CombinedOutput()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err != nil {
			w.WriteHeader(500)
			fmt.Fprintf(w, "failed: %v\n%s", err, string(b))
			return
		}
		fmt.Fprintf(w, "OK\n%s\noutput: %s\n", string(b), out)
	})

	mux.HandleFunc("/api/deploy", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		name := sanitize(body.Name)
		appDir := filepath.Join(root, "output", name)
		if _, err := os.Stat(filepath.Join(appDir, "cmd", "server", "main.go")); err != nil {
			http.Error(w, "app not found or not fullstack/backend", 404)
			return
		}
		token := os.Getenv("RENDER_API_KEY")
		if token == "" {
			token = os.Getenv("RENDER_TOKEN")
		}
		if token == "" {
			http.Error(w, "RENDER_API_KEY not set on studio process", 500)
			return
		}
		ownerID := os.Getenv("RENDER_OWNER_ID")
		if ownerID == "" {
			ownerID = "tea-d0404g2dbo4c73c94l20"
		}
		repo := os.Getenv("PER_FACTORY_REPO")
		if repo == "" {
			repo = "https://github.com/yecharlot/per-factory"
		}

		// Ensure latest code is on GitHub so Render can build rootDir
		_ = gitPush(root)

		deployMap := loadDeployMap(root)
		serviceName := "per-app-" + name

		// If already have service, trigger deploy
		if d, ok := deployMap[name]; ok && d.ServiceID != "" {
			url := "https://api.render.com/v1/services/" + d.ServiceID + "/deploys"
			reqBody := []byte(`{"clearCache":"do_not_clear"}`)
			req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(reqBody))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			writeJSON(w, map[string]any{
				"ok":         resp.StatusCode < 300,
				"action":     "redeploy",
				"status":     resp.StatusCode,
				"service_id": d.ServiceID,
				"url":        d.URL,
				"body":       json.RawMessage(b),
			})
			return
		}

		// Create new web service
		payload := map[string]any{
			"type":       "web_service",
			"name":       serviceName,
			"ownerId":    ownerID,
			"repo":       repo,
			"branch":     "main",
			"autoDeploy": "yes",
			"rootDir":    "output/" + name,
			"serviceDetails": map[string]any{
				"runtime": "go",
				"env":     "go",
				"plan":    "free",
				"region":  "oregon",
				"numInstances": 1,
				"envSpecificDetails": map[string]any{
					"buildCommand": "go build -o bin/server ./cmd/server",
					"startCommand": "./bin/server",
				},
			},
		}
		raw, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPost, "https://api.render.com/v1/services", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			w.WriteHeader(resp.StatusCode)
			w.Write(b)
			return
		}
		var created struct {
			Service struct {
				ID             string `json:"id"`
				ServiceDetails struct {
					URL string `json:"url"`
				} `json:"serviceDetails"`
				Name string `json:"name"`
			} `json:"service"`
			// sometimes API returns service at top level
			ID string `json:"id"`
		}
		_ = json.Unmarshal(b, &created)
		sid := created.Service.ID
		if sid == "" {
			sid = created.ID
		}
		url := created.Service.ServiceDetails.URL
		if url == "" && sid != "" {
			// fallback conventional URL
			url = "https://" + serviceName + ".onrender.com"
		}
		deployMap[name] = deployRec{ServiceID: sid, URL: url, Name: serviceName, At: time.Now().UTC().Format(time.RFC3339)}
		saveDeployMap(root, deployMap)
		writeJSON(w, map[string]any{
			"ok":         true,
			"action":     "create",
			"service_id": sid,
			"url":        url,
			"raw":        json.RawMessage(b),
		})
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "7171"
	}
	fmt.Println("PER Factory Studio on http://127.0.0.1:" + port)
	fmt.Println("Set RENDER_API_KEY to deploy from the UI.")
	http.ListenAndServe(":"+port, mux)
}

type deployRec struct {
	ServiceID string `json:"service_id"`
	URL       string `json:"url"`
	Name      string `json:"name"`
	At        string `json:"at"`
}

func loadDeployMap(root string) map[string]deployRec {
	m := map[string]deployRec{}
	b, err := os.ReadFile(filepath.Join(root, "studio", "deploys.json"))
	if err != nil {
		return m
	}
	_ = json.Unmarshal(b, &m)
	return m
}

func saveDeployMap(root string, m map[string]deployRec) {
	_ = os.MkdirAll(filepath.Join(root, "studio"), 0o755)
	b, _ := json.MarshalIndent(m, "", "  ")
	_ = os.WriteFile(filepath.Join(root, "studio", "deploys.json"), b, 0o644)
}

func gitPush(root string) error {
	// best-effort: commit is user's responsibility; try push current main
	cmd := exec.Command("git", "push", "origin", "main")
	cmd.Dir = root
	return cmd.Run()
}

func sanitize(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
