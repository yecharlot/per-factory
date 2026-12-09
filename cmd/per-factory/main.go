// Command per-factory generates PER-style vertical apps from a YAML domain spec.
// No Python required: go run ./cmd/per-factory specs/inventario.yaml -o output/inventario
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Spec struct {
	App struct {
		Name        string `yaml:"name"`
		Kind        string `yaml:"kind"`
		Module      string `yaml:"module"`
		Description string `yaml:"description"`
	} `yaml:"app"`
	Auth struct {
		Mode  string              `yaml:"mode"`
		Roles map[string][]string `yaml:"roles"`
	} `yaml:"auth"`
	Entities  []EntitySpec `yaml:"entities"`
	AIModules []struct {
		Name         string   `yaml:"name"`
		Role         string   `yaml:"role"`
		CanSuggest   []string `yaml:"can_suggest"`
		CannotCommit bool     `yaml:"cannot_commit"`
	} `yaml:"ai_modules"`
	Frontend struct {
		Theme string `yaml:"theme"`
		Pages []struct {
			Type    string `yaml:"type"`
			Title   string `yaml:"title"`
			Tagline string `yaml:"tagline"`
			CTA     string `yaml:"cta"`
			Entity  string `yaml:"entity"`
		} `yaml:"pages"`
	} `yaml:"frontend"`
}

type EntitySpec struct {
	Name         string   `yaml:"name"`
	Package      string   `yaml:"package"`
	Memory       []string `yaml:"memory"`
	Capabilities []string `yaml:"capabilities"`
	Transitions  []struct {
		Name       string   `yaml:"name"`
		Capability string   `yaml:"capability"`
		From       []string `yaml:"from"`
		To         string   `yaml:"to"`
		Delta      string   `yaml:"delta"`
	} `yaml:"transitions"`
	Invariants []string `yaml:"invariants"`
}

func main() {
	out := flag.String("o", "", "output directory")
	kind := flag.String("kind", "auto", "backend|frontend|fullstack|auto")
	flag.Parse()
	if flag.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "usage: per-factory <spec.yaml> [-o dir] [--kind auto|backend|frontend|fullstack]\n")
		os.Exit(2)
	}
	specPath := flag.Arg(0)
	data, err := os.ReadFile(specPath)
	must(err)
	var spec Spec
	must(yaml.Unmarshal(data, &spec))
	if spec.App.Name == "" {
		fail("app.name required")
	}
	k := *kind
	if k == "auto" || k == "" {
		k = spec.App.Kind
	}
	if k == "" {
		k = "fullstack"
	}
	if spec.App.Module == "" {
		spec.App.Module = "github.com/yecharlot/per-app-" + spec.App.Name
	}
	dest := *out
	if dest == "" {
		dest = filepath.Join("output", spec.App.Name)
	}
	_ = os.RemoveAll(dest)
	must(os.MkdirAll(dest, 0o755))

	switch k {
	case "backend":
		emitBackend(dest, &spec)
	case "frontend":
		emitFrontend(dest, &spec)
	case "fullstack":
		emitBackend(dest, &spec)
		emitFrontend(dest, &spec)
		// main already serves /app/
	default:
		fail("unknown kind " + k)
	}
	fmt.Printf("Generated %s app at %s\n", k, dest)
	if k != "frontend" {
		fmt.Printf("  cd %s && go run ./cmd/server\n", dest)
	}
}

func emitBackend(dest string, spec *Spec) {
	mod := spec.App.Module
	write(filepath.Join(dest, "go.mod"), fmt.Sprintf("module %s\n\ngo 1.22\n", mod))
	// auth
	var roles bytes.Buffer
	for role, caps := range spec.Auth.Roles {
		parts := make([]string, 0, len(caps))
		for _, c := range caps {
			parts = append(parts, fmt.Sprintf("%q", c))
		}
		roles.WriteString(fmt.Sprintf("\t\t%q: {%s},\n", role, strings.Join(parts, ", ")))
	}
	write(filepath.Join(dest, "internal/auth/auth.go"), fmt.Sprintf(`package auth

import (
	"context"
	"net/http"
	"strings"
)

type DevAuthenticator struct{}

func (DevAuthenticator) Authenticate(ctx context.Context, actorID string) error {
	if strings.TrimSpace(actorID) == "" {
		return errUnauthenticated
	}
	return nil
}

var errUnauthenticated = errString("unauthenticated")

type errString string

func (e errString) Error() string { return string(e) }

var RoleCapabilities = map[string][]string{
%s}

func ActorFromRequest(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", errUnauthenticated
	}
	const p = "Bearer "
	if !strings.HasPrefix(h, p) {
		return "", errUnauthenticated
	}
	actor := strings.TrimSpace(strings.TrimPrefix(h, p))
	if actor == "" {
		return "", errUnauthenticated
	}
	return actor, nil
}

func HasCapability(actor, capability string) bool {
	caps, ok := RoleCapabilities[actor]
	if !ok {
		return false
	}
	for _, c := range caps {
		if c == "*" || c == capability {
			return true
		}
	}
	return false
}
`, roles.String()))

	write(filepath.Join(dest, "internal/persist/memory.go"), `package persist

import (
	"context"
	"sync"
)

type MemoryStore struct {
	mu   sync.Mutex
	Data map[string]map[string]string
	Ver  map[string]uint64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{Data: map[string]map[string]string{}, Ver: map[string]uint64{}}
}

func (s *MemoryStore) Snapshot(_ context.Context, id string) (map[string]string, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.Data[id]
	if d == nil {
		return map[string]string{}, 0
	}
	cp := map[string]string{}
	for k, v := range d {
		cp[k] = v
	}
	return cp, s.Ver[id]
}

func (s *MemoryStore) Commit(_ context.Context, id string, expected uint64, next map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Ver[id] != expected {
		return errStale
	}
	cp := map[string]string{}
	for k, v := range next {
		cp[k] = v
	}
	s.Data[id] = cp
	s.Ver[id] = expected + 1
	return nil
}

var errStale = errString("stale version")
var errUnauthorized = errString("unauthorized")
var errInvariant = errString("invariant rejected")

type errString string

func (e errString) Error() string { return string(e) }

func ErrStale() error        { return errStale }
func ErrUnauthorized() error { return errUnauthorized }
func ErrInvariant() error    { return errInvariant }
`)

	// AI
	names := []string{}
	for _, m := range spec.AIModules {
		names = append(names, m.Name)
	}
	write(filepath.Join(dest, "internal/ai/proposer.go"), fmt.Sprintf(`package ai

type Proposal struct {
	Entity     string            `+"`json:\"entity\"`"+`
	Transition string            `+"`json:\"transition\"`"+`
	Payload    map[string]string `+"`json:\"payload\"`"+`
}

type Proposer interface {
	Suggest(entity string, snapshot map[string]string, version uint64) ([]Proposal, error)
}

var Enabled = []string{%s}

type NullProposer struct{}

func (NullProposer) Suggest(string, map[string]string, uint64) ([]Proposal, error) {
	return nil, nil
}
`, goStrings(names)))

	write(filepath.Join(dest, "internal/api/server.go"), `package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type TransitionFunc func(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error)

type Server struct {
	Read             map[string]func(ctx context.Context, id string) (map[string]string, uint64)
	Tx               map[string]TransitionFunc
	ActorFromRequest func(*http.Request) (string, error)
}

type proposeBody struct {
	ExpectedVersion uint64            `+"`json:\"expected_version\"`"+`
	Payload         map[string]string `+"`json:\"payload\"`"+`
	TransitionID    string            `+"`json:\"transition_id\"`"+`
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
			switch msg {
			case "unauthorized":
				code = 403
			case "stale version":
				code = 409
			case "unauthenticated":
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
`)

	for _, ent := range spec.Entities {
		emitEntity(dest, mod, ent)
	}
	emitMain(dest, mod, spec)

	write(filepath.Join(dest, "README.md"), fmt.Sprintf(`# %s (PER Factory)

%s

## Run

`+"```bash"+`
go run ./cmd/server
`+"```"+`

- GET /health
- GET /api/{entity}/{id}
- POST /api/{entity}/{id}/{transition}  body: {"expected_version":0,"payload":{...}}
- Auth: Authorization: Bearer <role>
- UI: /app/

## Render

See render.yaml
`, spec.App.Name, spec.App.Description))

	write(filepath.Join(dest, "render.yaml"), fmt.Sprintf(`services:
  - type: web
    name: per-app-%s
    runtime: go
    plan: free
    buildCommand: go build -o bin/server ./cmd/server
    startCommand: ./bin/server
    envVars:
      - key: PORT
        value: "8080"
`, spec.App.Name))
}

func emitEntity(dest, mod string, ent EntitySpec) {
	pkg := ent.Package
	if pkg == "" {
		pkg = snake(ent.Name)
	}
	var methods, applyFns strings.Builder
	for _, tr := range ent.Transitions {
		methods.WriteString(fmt.Sprintf(`
func (e *Entity) %s(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {
	if !auth.HasCapability(actor, %q) {
		return 0, persist.ErrUnauthorized()
	}
	cur, ver := e.store.Snapshot(ctx, id)
	if ver != expected {
		return 0, persist.ErrStale()
	}
	next := map[string]string{}
	for k, v := range cur {
		next[k] = v
	}
	for k, v := range payload {
		if k == "quantity" || k == "delta" {
			continue
		}
		next[k] = v
	}
	if err := apply%s(next, payload); err != nil {
		return 0, err
	}
	if err := checkInvariants(next); err != nil {
		return 0, err
	}
	if err := e.store.Commit(ctx, id, expected, next); err != nil {
		return 0, err
	}
	return expected + 1, nil
}
`, tr.Name, tr.Capability, tr.Name))

		var body strings.Builder
		if tr.To != "" {
			body.WriteString(fmt.Sprintf("\tnext[\"status\"] = %q\n", tr.To))
		}
		switch tr.Delta {
		case "positive":
			body.WriteString(`	d := atoi(payload["quantity"])
	if d <= 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) + d)
`)
		case "negative":
			body.WriteString(`	d := atoi(payload["quantity"])
	if d <= 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) - d)
`)
		case "nonzero":
			body.WriteString(`	d := atoi(payload["delta"])
	if d == 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) + d)
`)
		default:
			if tr.To == "" {
				body.WriteString("\t// payload fields already merged\n")
			}
		}
		applyFns.WriteString(fmt.Sprintf("func apply%s(next, payload map[string]string) error {\n%s\treturn nil\n}\n", tr.Name, body.String()))
	}

	var inv strings.Builder
	for _, name := range ent.Invariants {
		switch name {
		case "quantity_non_negative":
			inv.WriteString("\tif atoi(m[\"quantity\"]) < 0 {\n\t\treturn persist.ErrInvariant()\n\t}\n")
		case "product_and_warehouse_required":
			inv.WriteString("\tif m[\"product_id\"] == \"\" || m[\"warehouse_id\"] == \"\" {\n\t\treturn persist.ErrInvariant()\n\t}\n")
		case "amount_positive":
			inv.WriteString("\tif m[\"amount\"] != \"\" && atoi(m[\"amount\"]) <= 0 {\n\t\treturn persist.ErrInvariant()\n\t}\n")
		default:
			inv.WriteString("\t// invariant: " + name + "\n")
		}
	}
	if inv.Len() == 0 {
		inv.WriteString("\t_ = m\n")
	}

	write(filepath.Join(dest, "internal/domain", pkg, "entity.go"), fmt.Sprintf(`package %s

import (
	"context"
	"strconv"

	"%s/internal/auth"
	"%s/internal/persist"
)

// %s — generated PER-style entity. Memory: %s

type Entity struct {
	store *persist.MemoryStore
}

func New(store *persist.MemoryStore) *Entity {
	return &Entity{store: store}
}

func (e *Entity) Read(ctx context.Context, id string) (map[string]string, uint64) {
	return e.store.Snapshot(ctx, id)
}
%s
func checkInvariants(m map[string]string) error {
%s	return nil
}

%s
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
func itoa(n int) string { return strconv.Itoa(n) }
`, pkg, mod, mod, ent.Name, strings.Join(ent.Memory, ", "), methods.String(), inv.String(), applyFns.String()))
}

func emitMain(dest, mod string, spec *Spec) {
	var imports, news, reads, txs strings.Builder
	imports.WriteString("\t\"context\"\n\t\"fmt\"\n\t\"log\"\n\t\"net/http\"\n\t\"os\"\n")
	imports.WriteString(fmt.Sprintf("\t%q\n", mod+"/internal/api"))
	imports.WriteString(fmt.Sprintf("\t%q\n", mod+"/internal/auth"))
	imports.WriteString(fmt.Sprintf("\t%q\n", mod+"/internal/persist"))
	news.WriteString("\tstore := persist.NewMemoryStore()\n")
	for _, ent := range spec.Entities {
		pkg := ent.Package
		if pkg == "" {
			pkg = snake(ent.Name)
		}
		imports.WriteString(fmt.Sprintf("\t%q\n", mod+"/internal/domain/"+pkg))
		news.WriteString(fmt.Sprintf("\t%sEntity := %s.New(store)\n", pkg, pkg))
		reads.WriteString(fmt.Sprintf("\t\t%q: %sEntity.Read,\n", pkg, pkg))
		for _, tr := range ent.Transitions {
			txs.WriteString(fmt.Sprintf("\t\t%q: %sEntity.%s,\n", pkg+"/"+strings.ToLower(tr.Name), pkg, tr.Name))
		}
	}
	write(filepath.Join(dest, "cmd/server/main.go"), fmt.Sprintf(`package main

import (
%s)

func main() {
%s
	srv := &api.Server{
		Read: map[string]func(ctx context.Context, id string) (map[string]string, uint64){
%s		},
		Tx: map[string]api.TransitionFunc{
%s		},
		ActorFromRequest: auth.ActorFromRequest,
	}
	_ = persist.NewMemoryStore
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("PER factory app listening on :" + port)
	mux := http.NewServeMux()
	mux.Handle("/", srv.Handler())
	fs := http.FileServer(http.Dir("web"))
	mux.Handle("/app/", http.StripPrefix("/app/", fs))
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
`, imports.String(), news.String(), reads.String(), txs.String()))
}

func emitFrontend(dest string, spec *Spec) {
	theme := spec.Frontend.Theme
	if theme == "" {
		theme = "slate"
	}
	bg, ac := "#0f172a", "#38bdf8"
	switch theme {
	case "indigo":
		bg, ac = "#1e1b4b", "#818cf8"
	case "violet":
		bg, ac = "#2e1065", "#c084fc"
	}
	var sections strings.Builder
	entityPkg := "entity"
	if len(spec.Entities) > 0 {
		entityPkg = spec.Entities[0].Package
		if entityPkg == "" {
			entityPkg = snake(spec.Entities[0].Name)
		}
	}
	pages := spec.Frontend.Pages
	if len(pages) == 0 {
		pages = []struct {
			Type    string `yaml:"type"`
			Title   string `yaml:"title"`
			Tagline string `yaml:"tagline"`
			CTA     string `yaml:"cta"`
			Entity  string `yaml:"entity"`
		}{{Type: "landing", Title: spec.App.Name}}
	}
	for _, p := range pages {
		switch p.Type {
		case "landing":
			cta := p.CTA
			if cta == "" {
				cta = "Abrir consola"
			}
			sections.WriteString(fmt.Sprintf(`<section class="hero">
  <h1>%s</h1>
  <p class="tag">%s</p>
  <a class="cta" href="#console">%s</a>
</section>
`, esc(p.Title), esc(p.Tagline), esc(cta)))
		case "pricing":
			sections.WriteString(`<section class="card-grid" id="pricing">
  <article class="card"><h3>Starter</h3><p>Dominio + API</p></article>
  <article class="card"><h3>Pro</h3><p>Fullstack + roles</p></article>
  <article class="card"><h3>Factory</h3><p>IA proponente opcional</p></article>
</section>
`)
		case "dashboard":
			title := p.Title
			if title == "" {
				title = "Dashboard"
			}
			sections.WriteString(fmt.Sprintf(`<section class="panel" id="dashboard">
  <h2>%s</h2>
  <p>Mutaciones como propuestas con <code>expected_version</code>.</p>
</section>
`, esc(title)))
		case "entity_console":
			var opts strings.Builder
			for _, ent := range spec.Entities {
				for _, tr := range ent.Transitions {
					opts.WriteString(fmt.Sprintf(`<option value="%s">%s</option>`, strings.ToLower(tr.Name), tr.Name))
				}
			}
			sections.WriteString(fmt.Sprintf(`<section class="panel" id="console">
  <h2>Consola</h2>
  <label>API base</label>
  <input id="apiBase" value="" placeholder="https://tu-api.onrender.com" />
  <label>Entity id</label>
  <input id="entId" value="sku-1" />
  <label>Actor (Bearer)</label>
  <input id="actor" value="clerk" />
  <button type="button" onclick="loadSnap()">GET snapshot</button>
  <pre id="snap">{}</pre>
  <label>Transición</label>
  <select id="tx">%s</select>
  <label>Payload JSON</label>
  <textarea id="payload">{"quantity":"2"}</textarea>
  <button type="button" onclick="propose()">POST proponer</button>
  <pre id="out"></pre>
</section>
`, opts.String()))
		}
	}
	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="es">
<head>
<meta charset="UTF-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>%s</title>
<style>
:root { --bg:%s; --ac:%s; --card:#1e293b; --tx:#f8fafc; --mu:#94a3b8; }
* { box-sizing:border-box; }
body { margin:0; font-family:system-ui,sans-serif; background:var(--bg); color:var(--tx); }
.hero { padding:72px 20px; text-align:center; }
.hero h1 { font-size:clamp(28px,5vw,48px); margin:0 0 12px; }
.tag { color:var(--mu); max-width:560px; margin:0 auto 20px; }
.cta { display:inline-block; background:var(--ac); color:#0f172a; padding:12px 18px; border-radius:10px; font-weight:800; text-decoration:none; }
.panel, .card-grid { max-width:800px; margin:0 auto; padding:24px 16px 48px; }
.card-grid { display:grid; gap:12px; grid-template-columns:repeat(auto-fit,minmax(180px,1fr)); }
.card { background:var(--card); padding:16px; border-radius:12px; border:1px solid #334155; }
label { display:block; font-size:12px; color:var(--mu); margin:10px 0 4px; }
input, select, textarea, button { width:100%%; padding:10px; border-radius:8px; border:1px solid #334155; background:#0b1120; color:var(--tx); }
button { background:var(--ac); color:#0f172a; font-weight:800; border:none; cursor:pointer; margin-top:10px; }
pre { background:#0b1120; padding:12px; border-radius:8px; overflow:auto; font-size:12px; }
</style>
</head>
<body>
%s
<script>
const entity = %q;
const base = () => (document.getElementById('apiBase')?.value || location.origin).replace(/\/$/, '');
async function loadSnap() {
  const id = document.getElementById('entId').value;
  const r = await fetch(base() + '/api/' + entity + '/' + id);
  document.getElementById('snap').textContent = await r.text();
  try { window.__ver = JSON.parse(document.getElementById('snap').textContent).version || 0; } catch {}
}
async function propose() {
  const id = document.getElementById('entId').value;
  const tx = document.getElementById('tx').value;
  const actor = document.getElementById('actor').value;
  let payload = {};
  try { payload = JSON.parse(document.getElementById('payload').value || '{}'); } catch(e) {
    document.getElementById('out').textContent = 'payload JSON inválido'; return;
  }
  const r = await fetch(base() + '/api/' + entity + '/' + id + '/' + tx, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Authorization': 'Bearer ' + actor },
    body: JSON.stringify({ expected_version: window.__ver || 0, payload }),
  });
  document.getElementById('out').textContent = r.status + ' ' + await r.text();
  if (r.ok) loadSnap();
}
</script>
</body>
</html>
`, esc(spec.App.Name), bg, ac, sections.String(), entityPkg)
	write(filepath.Join(dest, "web/index.html"), html)
	if _, err := os.Stat(filepath.Join(dest, "README.md")); err != nil {
		write(filepath.Join(dest, "README.md"), "# "+spec.App.Name+"\n\nFrontend generado por PER Factory.\n")
	}
}

func goStrings(ss []string) string {
	parts := make([]string, len(ss))
	for i, s := range ss {
		parts[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(parts, ", ")
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r + 32)
		} else {
			b.WriteRune(r)
		}
	}
	s := strings.ToLower(b.String())
	return strings.Trim(nonAlnum.ReplaceAllString(s, "_"), "_")
}

func esc(s string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func write(path, content string) {
	must(os.MkdirAll(filepath.Dir(path), 0o755))
	must(os.WriteFile(path, []byte(content), 0o644))
}

func must(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
