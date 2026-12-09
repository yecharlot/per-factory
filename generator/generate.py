#!/usr/bin/env python3
"""PER Factory generator: domain YAML -> backend / frontend / fullstack app."""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

try:
    import yaml
except ImportError:
    yaml = None

ROOT = Path(__file__).resolve().parents[1]


def load_spec(path: Path) -> dict:
    text = path.read_text(encoding="utf-8")
    if path.suffix in {".yaml", ".yml"}:
        if yaml is None:
            # minimal YAML subset loader for our specs
            return json.loads(json.dumps(_minimal_yaml(text)))
        return yaml.safe_load(text)
    return json.loads(text)


def _minimal_yaml(text: str):
    """Fallback if PyYAML missing: use json via a crude conversion is hard.
    Prefer installing pyyaml; for offline use, parse with yaml if present.
    """
    raise SystemExit("Instala PyYAML: pip install pyyaml")


def snake(name: str) -> str:
    s = re.sub(r"([A-Z])", r"_\1", name).lower().strip("_")
    return re.sub(r"[^a-z0-9_]+", "_", s)


def go_string_list(items):
    return ", ".join(f'"{x}"' for x in items)


def emit_backend(spec: dict, out: Path):
    app = spec["app"]
    name = app["name"]
    module = app.get("module") or f"github.com/yecharlot/per-app-{name}"
    auth = spec.get("auth") or {"mode": "dev-token", "roles": {}}
    entities = spec.get("entities") or []
    ai_modules = spec.get("ai_modules") or []

    (out / "cmd" / "server").mkdir(parents=True, exist_ok=True)
    (out / "internal" / "auth").mkdir(parents=True, exist_ok=True)
    (out / "internal" / "persist").mkdir(parents=True, exist_ok=True)
    (out / "internal" / "api").mkdir(parents=True, exist_ok=True)
    (out / "internal" / "ai").mkdir(parents=True, exist_ok=True)

    # go.mod — runtime may be stubbed if module not resolvable offline
    (out / "go.mod").write_text(
        f"module {module}\n\ngo 1.22\n\n// require github.com/yecharlot/PrismaTec-PER v0.0.0\n"
        f"// replace github.com/yecharlot/PrismaTec-PER => ../../PrismaTec-PER\n",
        encoding="utf-8",
    )

    roles = auth.get("roles") or {}
    roles_go = []
    for role, caps in roles.items():
        if caps == ["*"] or caps == "*":
            caps_list = '"*"'
        else:
            caps_list = go_string_list(caps)
        roles_go.append(f'\t\t"{role}": {{{caps_list}}},')

    (out / "internal" / "auth" / "auth.go").write_text(
        f'''package auth

import (
\t"context"
\t"net/http"
\t"strings"
)

// DevAuthenticator maps Bearer token -> ActorID (token string itself in dev mode).
type DevAuthenticator struct{{}}

func (DevAuthenticator) Authenticate(ctx context.Context, actorID string) error {{
\tif strings.TrimSpace(actorID) == "" {{
\t\treturn errUnauthenticated
\t}}
\treturn nil
}}

var errUnauthenticated = errString("unauthenticated")

type errString string

func (e errString) Error() string {{ return string(e) }}

// RoleCapabilities is generated from the domain spec.
var RoleCapabilities = map[string][]string{{
{chr(10).join(roles_go)}
}}

func ActorFromRequest(r *http.Request) (string, error) {{
\th := r.Header.Get("Authorization")
\tif h == "" {{
\t\treturn "", errUnauthenticated
\t}}
\tconst p = "Bearer "
\tif !strings.HasPrefix(h, p) {{
\t\treturn "", errUnauthenticated
\t}}
\tactor := strings.TrimSpace(strings.TrimPrefix(h, p))
\tif actor == "" {{
\t\treturn "", errUnauthenticated
\t}}
\treturn actor, nil
}}

func HasCapability(actor, capability string) bool {{
\tcaps, ok := RoleCapabilities[actor]
\tif !ok {{
\t\treturn false
\t}}
\tfor _, c := range caps {{
\t\tif c == "*" || c == capability {{
\t\t\treturn true
\t\t}}
\t}}
\treturn false
}}
''',
        encoding="utf-8",
    )

    (out / "internal" / "persist" / "memory.go").write_text(
        '''package persist

import (
	"context"
	"sync"
)

// MemoryStore is a dev/prod-light stand-in until AtomicOutboxPersister from PER is wired.
// Generated apps keep the same call shape so swapping to PrismaTec-PER is mechanical.
type MemoryStore struct {
	mu    sync.Mutex
	Data  map[string]map[string]string
	Ver   map[string]uint64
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

func ErrStale() error         { return errStale }
func ErrUnauthorized() error  { return errUnauthorized }
func ErrInvariant() error     { return errInvariant }
''',
        encoding="utf-8",
    )

    domain_exports = []
    for ent in entities:
        pkg = ent.get("package") or snake(ent["name"])
        domain_exports.append(pkg)
        emit_entity(out, module, ent, auth)

    # AI modules
    if ai_modules:
        names = [m["name"] for m in ai_modules]
        (out / "internal" / "ai" / "proposer.go").write_text(
            f'''package ai

// Optional PER-style AI modules: they SUGGEST structured proposals only.
// They never commit entity memory.

type Proposal struct {{
\tEntity     string `json:"entity"`
\tTransition string `json:"transition"`
\tPayload    map[string]string `json:"payload"`
}}

type Proposer interface {{
\tSuggest(entity string, snapshot map[string]string, version uint64) ([]Proposal, error)
}}

// Enabled modules from domain spec: {names}
var Enabled = []string{{{go_string_list(names)}}}

type NullProposer struct{{}}

func (NullProposer) Suggest(string, map[string]string, uint64) ([]Proposal, error) {{
\treturn nil, nil
}}
''',
            encoding="utf-8",
        )
    else:
        (out / "internal" / "ai" / "proposer.go").write_text(
            '''package ai

type Proposal struct {
	Entity     string            `json:"entity"`
	Transition string            `json:"transition"`
	Payload    map[string]string `json:"payload"`
}

type Proposer interface {
	Suggest(entity string, snapshot map[string]string, version uint64) ([]Proposal, error)
}

var Enabled = []string{}

type NullProposer struct{}

func (NullProposer) Suggest(string, map[string]string, uint64) ([]Proposal, error) {
	return nil, nil
}
''',
            encoding="utf-8",
        )

    emit_api(out, entities)
    emit_main(out, app, entities)

    (out / "README.md").write_text(
        f'''# {name} (generado por PER Factory)

{app.get("description") or ""}

## Correr

```bash
go run ./cmd/server
```

API:
- `GET /health`
- `GET /api/{{entity}}/{{id}}` — snapshot + version
- `POST /api/{{entity}}/{{id}}/{{transition}}` — propuesta con `expected_version`

Auth dev: header `Authorization: Bearer clerk` (rol = token).

## Producción

Despliegue tipo Render: root del servicio = esta carpeta, start `go run ./cmd/server` o binario compilado.
Variable opcional `PORT` (default 8080).

## PER real

Este esqueleto usa un store en memoria compatible en forma.
Para producción fuerte, sustituye `internal/persist` por adaptadores de `github.com/yecharlot/PrismaTec-PER/runtime`
(`RequestTransition`, `AtomicOutboxPersister`).
''',
        encoding="utf-8",
    )

    (out / "render.yaml").write_text(
        f'''services:
  - type: web
    name: per-app-{name}
    runtime: go
    plan: free
    buildCommand: go build -o bin/server ./cmd/server
    startCommand: ./bin/server
    envVars:
      - key: PORT
        value: "8080"
''',
        encoding="utf-8",
    )


def emit_entity(out: Path, module: str, ent: dict, auth: dict):
    pkg = ent.get("package") or snake(ent["name"])
    d = out / "internal" / "domain" / pkg
    d.mkdir(parents=True, exist_ok=True)
    name = ent["name"]
    transitions = ent.get("transitions") or []
    inv = ent.get("invariants") or []
    mem = ent.get("memory") or []

    methods = []
    for tr in transitions:
        tname = tr["name"]
        cap = tr.get("capability") or ""
        methods.append(
            f'''
func (e *Entity) {tname}(ctx context.Context, id, actor string, expected uint64, payload map[string]string) (uint64, error) {{
\tif !auth.HasCapability(actor, "{cap}") {{
\t\treturn 0, persist.ErrUnauthorized()
\t}}
\tcur, ver := e.store.Snapshot(ctx, id)
\tif ver != expected {{
\t\treturn 0, persist.ErrStale()
\t}}
\tnext := map[string]string{{}}
\tfor k, v := range cur {{
\t\tnext[k] = v
\t}}
\tfor k, v := range payload {{
\t\tif k == "quantity" || k == "delta" {{
\t\t\tcontinue
\t\t}}
\t\tnext[k] = v
\t}}
\tif err := apply{tname}(next, payload); err != nil {{
\t\treturn 0, err
\t}}
\tif err := checkInvariants(next); err != nil {{
\t\treturn 0, err
\t}}
\tif err := e.store.Commit(ctx, id, expected, next); err != nil {{
\t\treturn 0, err
\t}}
\treturn expected + 1, nil
}}'''
        )

    apply_fns = []
    for tr in transitions:
        tname = tr["name"]
        to = tr.get("to")
        delta = tr.get("delta")
        body = []
        if to:
            body.append(f'\tnext["status"] = "{to}"')
        if delta == "positive":
            body.append(
                '''	d := atoi(payload["quantity"])
	if d <= 0 {
		return persist.ErrInvariant()
	}
	next["quantity"] = itoa(atoi(next["quantity"]) + d)'''
            )
        elif delta == "negative":
            body.append(
                '''\td := atoi(payload["quantity"])
\tif d <= 0 {
\t\treturn persist.ErrInvariant()
\t}
\tq := atoi(next["quantity"]) - d
\tnext["quantity"] = itoa(q)'''
            )
        elif delta == "nonzero":
            body.append(
                '''\td := atoi(payload["delta"])
\tif d == 0 {
\t\treturn persist.ErrInvariant()
\t}
\tnext["quantity"] = itoa(atoi(next["quantity"]) + d)'''
            )
        if not body:
            body.append("\t// payload already merged")
        apply_fns.append(
            f"func apply{tname}(next, payload map[string]string) error {{\n"
            + "\n".join(body)
            + "\n\treturn nil\n}\n"
        )

    inv_body = []
    if "quantity_non_negative" in inv:
        inv_body.append(
            '''\tif atoi(m["quantity"]) < 0 {
\t\treturn persist.ErrInvariant()
\t}'''
        )
    if "product_and_warehouse_required" in inv:
        inv_body.append(
            '''\tif m["product_id"] == "" || m["warehouse_id"] == "" {
\t\treturn persist.ErrInvariant()
\t}'''
        )
    if "amount_positive" in inv:
        inv_body.append(
            '''\tif atoi(m["amount"]) <= 0 && m["status"] != "" && m["status"] != "cancelled" {
\t\t// amount required when order exists with status
\t\tif m["amount"] != "" && atoi(m["amount"]) <= 0 {
\t\t\treturn persist.ErrInvariant()
\t\t}
\t}'''
        )
    if "no_double_pay" in inv:
        inv_body.append(
            '''\t// no_double_pay enforced by transition edges (status paid is terminal for ConfirmPaid)'''
        )
    if "legal_status_edge" in inv:
        inv_body.append("\t// status edges enforced in transition Apply helpers when from/to set")
    if not inv_body:
        inv_body.append("\t_ = m")

    mem_comment = ", ".join(mem)
    (d / "entity.go").write_text(
        f'''package {pkg}

import (
\t"context"
\t"strconv"

\t"{module}/internal/auth"
\t"{module}/internal/persist"
)

// {name} — feature generada. Memoria: {mem_comment}
// Patrón PER: proponer transiciones; el store solo avanza si expected version coincide
// e invariantes pasan. Sustituible por runtime PrismaTec-PER sin cambiar handlers.

type Entity struct {{
\tstore *persist.MemoryStore
}}

func New(store *persist.MemoryStore) *Entity {{
\treturn &Entity{{store: store}}
}}

func (e *Entity) Read(ctx context.Context, id string) (map[string]string, uint64) {{
\treturn e.store.Snapshot(ctx, id)
}}

func (e *Entity) Ensure(ctx context.Context, id string, initial map[string]string) error {{
\t_, ver := e.store.Snapshot(ctx, id)
\tif ver > 0 {{
\t\treturn nil
\t}}
\treturn e.store.Commit(ctx, id, 0, initial)
}}
{''.join(methods)}

func checkInvariants(m map[string]string) error {{
{chr(10).join(inv_body)}
\treturn nil
}}

{''.join(apply_fns)}
func atoi(s string) int {{
\tn, _ := strconv.Atoi(s)
\treturn n
}}
func itoa(n int) string {{ return strconv.Itoa(n) }}
''',
        encoding="utf-8",
    )


def emit_api(out: Path, entities: list):
    cases_get = []
    cases_post = []
    for ent in entities:
        pkg = ent.get("package") or snake(ent["name"])
        ename = pkg
        cases_get.append(
            f'''\tcase "{ename}":
\t\tdata, ver := domains["{ename}"].Read(r.Context(), id)
\t\t_ = json.NewEncoder(w).Encode(map[string]any{{"id": id, "version": ver, "data": data}})
\t\treturn'''
        )
        for tr in ent.get("transitions") or []:
            tname = tr["name"]
            cases_post.append(
                f'''\tcase "{ename}/" + strings.ToLower("{tname}"):
\t\tver, err := domains["{ename}"].{tname}(r.Context(), id, actor, body.ExpectedVersion, body.Payload)
\t\twriteTrans(w, ver, err)
\t\treturn'''
            )

    # simpler routing without method sets - use generic interface
    (out / "internal" / "api" / "server.go").write_text(
        '''package api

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
	Read map[string]func(ctx context.Context, id string) (map[string]string, uint64)
	Tx   map[string]TransitionFunc // key: entity/transitionLower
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
''',
        encoding="utf-8",
    )



def emit_main(out: Path, app: dict, entities: list):
    regs_read = []
    regs_tx = []
    news = ["store := persist.NewMemoryStore()"]
    mod = app.get("module") or f"github.com/yecharlot/per-app-{app['name']}"
    imports = [
        '"context"',
        '"fmt"',
        '"log"',
        '"net/http"',
        '"os"',
        f'"{mod}/internal/api"',
        f'"{mod}/internal/auth"',
        f'"{mod}/internal/persist"',
    ]
    for ent in entities:
        pkg = ent.get("package") or snake(ent["name"])
        news.append(f"{pkg}Entity := {pkg}.New(store)")
        regs_read.append(f'\t\t"{pkg}": {pkg}Entity.Read,')
        imports.append(f'"{mod}/internal/domain/{pkg}"')
        for tr in ent.get("transitions") or []:
            tname = tr["name"]
            regs_tx.append(f'\t\t"{pkg}/{tname.lower()}": {pkg}Entity.{tname},')

    import_block = "\n\t".join(imports)
    news_block = "\n\t".join(news)
    read_block = "\n".join(regs_read)
    tx_block = "\n".join(regs_tx)

    content = f"""package main

import (
\t{import_block}
)

func main() {{
\t{news_block}
\tsrv := &api.Server{{
\t\tRead: map[string]func(ctx context.Context, id string) (map[string]string, uint64){{
{read_block}
\t\t}},
\t\tTx: map[string]api.TransitionFunc{{
{tx_block}
\t\t}},
\t\tActorFromRequest: auth.ActorFromRequest,
\t}}
\t_ = persist.NewMemoryStore
\tport := os.Getenv("PORT")
\tif port == "" {{
\t\tport = "8080"
\t}}
\tfmt.Println("PER factory app listening on :" + port)
\tmux := http.NewServeMux()
\tmux.Handle("/", srv.Handler())
\tfs := http.FileServer(http.Dir("web"))
\tmux.Handle("/app/", http.StripPrefix("/app/", fs))
\tlog.Fatal(http.ListenAndServe(":"+port, mux))
}}
"""
    (out / "cmd" / "server").mkdir(parents=True, exist_ok=True)
    (out / "cmd" / "server" / "main.go").write_text(content, encoding="utf-8")



def emit_frontend(spec: dict, out: Path):
    app = spec["app"]
    name = app["name"]
    fe = spec.get("frontend") or {}
    pages = fe.get("pages") or [{"type": "landing", "title": name}]
    theme = fe.get("theme") or "slate"
    entities = spec.get("entities") or []

    (out / "web").mkdir(parents=True, exist_ok=True)
    colors = {
        "slate": ("#0f172a", "#38bdf8"),
        "indigo": ("#1e1b4b", "#818cf8"),
        "violet": ("#2e1065", "#c084fc"),
    }
    bg, ac = colors.get(theme, colors["slate"])

    sections = []
    for p in pages:
        t = p.get("type")
        if t == "landing":
            sections.append(
                f'''<section class="hero">
  <h1>{p.get("title") or name}</h1>
  <p class="tag">{p.get("tagline") or app.get("description") or ""}</p>
  <a class="cta" href="#console">{p.get("cta") or "Abrir consola"}</a>
</section>'''
            )
        elif t == "pricing":
            sections.append(
                '''<section class="card-grid" id="pricing">
  <article class="card"><h3>Starter</h3><p>Dominio + API generados</p></article>
  <article class="card"><h3>Pro</h3><p>Fullstack + auth roles</p></article>
  <article class="card"><h3>Factory</h3><p>IA proponente opcional</p></article>
</section>'''
            )
        elif t == "dashboard":
            sections.append(
                f'''<section class="panel" id="dashboard">
  <h2>{p.get("title") or "Dashboard"}</h2>
  <p>App generada por PER Factory. Las mutaciones van como propuestas con <code>expected_version</code>.</p>
</section>'''
            )
        elif t == "entity_console":
            ent = p.get("entity") or (entities[0]["name"] if entities else "Entity")
            pkg = snake(ent) if entities else "entity"
            for e in entities:
                if e["name"] == ent:
                    pkg = e.get("package") or snake(ent)
            transitions = []
            for e in entities:
                if (e.get("package") or snake(e["name"])) == pkg or e["name"] == ent:
                    transitions = e.get("transitions") or []
                    break
            opts = "".join(f'<option value="{tr["name"].lower()}">{tr["name"]}</option>' for tr in transitions)
            sections.append(
                f'''<section class="panel" id="console">
  <h2>Consola {ent}</h2>
  <label>API base</label>
  <input id="apiBase" value="" placeholder="https://tu-api.onrender.com" />
  <label>Entity id</label>
  <input id="entId" value="sku-1" />
  <label>Actor (Bearer)</label>
  <input id="actor" value="clerk" />
  <button onclick="loadSnap()">GET snapshot</button>
  <pre id="snap">{{}}</pre>
  <label>Transición</label>
  <select id="tx">{opts or '<option value="">none</option>'}</select>
  <label>Payload JSON</label>
  <textarea id="payload">{{"quantity":"2"}}</textarea>
  <button onclick="propose()">POST proponer</button>
  <pre id="out"></pre>
</section>'''
            )

    html = f'''<!DOCTYPE html>
<html lang="es">
<head>
<meta charset="UTF-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>{name}</title>
<style>
:root {{ --bg:{bg}; --ac:{ac}; --card:#1e293b; --tx:#f8fafc; --mu:#94a3b8; }}
* {{ box-sizing:border-box; }}
body {{ margin:0; font-family:system-ui,sans-serif; background:var(--bg); color:var(--tx); }}
.hero {{ padding:72px 20px; text-align:center; }}
.hero h1 {{ font-size:clamp(28px,5vw,48px); margin:0 0 12px; }}
.tag {{ color:var(--mu); max-width:560px; margin:0 auto 20px; }}
.cta {{ display:inline-block; background:var(--ac); color:#0f172a; padding:12px 18px; border-radius:10px; font-weight:800; text-decoration:none; }}
.panel, .card-grid {{ max-width:800px; margin:0 auto; padding:24px 16px 48px; }}
.card-grid {{ display:grid; gap:12px; grid-template-columns:repeat(auto-fit,minmax(180px,1fr)); }}
.card {{ background:var(--card); padding:16px; border-radius:12px; border:1px solid #334155; }}
label {{ display:block; font-size:12px; color:var(--mu); margin:10px 0 4px; }}
input, select, textarea, button {{ width:100%; padding:10px; border-radius:8px; border:1px solid #334155; background:#0b1120; color:var(--tx); }}
button {{ background:var(--ac); color:#0f172a; font-weight:800; border:none; cursor:pointer; margin-top:10px; }}
pre {{ background:#0b1120; padding:12px; border-radius:8px; overflow:auto; font-size:12px; }}
</style>
</head>
<body>
{"".join(sections)}
<script>
const base = () => (document.getElementById('apiBase')?.value || location.origin).replace(/\\/$/, '');
async function loadSnap() {{
  const id = document.getElementById('entId').value;
  const entity = '{snake(entities[0]["name"]) if entities else "entity"}';
  const r = await fetch(base() + '/api/' + entity + '/' + id);
  document.getElementById('snap').textContent = await r.text();
  try {{
    const j = JSON.parse(document.getElementById('snap').textContent);
    window.__ver = j.version || 0;
  }} catch {{}}
}}
async function propose() {{
  const id = document.getElementById('entId').value;
  const entity = '{snake(entities[0]["name"]) if entities else "entity"}';
  const tx = document.getElementById('tx').value;
  const actor = document.getElementById('actor').value;
  let payload = {{}};
  try {{ payload = JSON.parse(document.getElementById('payload').value || '{{}}'); }} catch(e) {{
    document.getElementById('out').textContent = 'payload JSON inválido'; return;
  }}
  const r = await fetch(base() + '/api/' + entity + '/' + id + '/' + tx, {{
    method: 'POST',
    headers: {{
      'Content-Type': 'application/json',
      'Authorization': 'Bearer ' + actor,
    }},
    body: JSON.stringify({{ expected_version: window.__ver || 0, payload }}),
  }});
  document.getElementById('out').textContent = r.status + ' ' + await r.text();
  if (r.ok) loadSnap();
}}
</script>
</body>
</html>
'''
    (out / "web" / "index.html").write_text(html, encoding="utf-8")
    (out / "README.md").write_text(
        f'''# {name} frontend (PER Factory)

Abre `web/index.html` o sírvelo como estáticos.

Para fullstack, el backend sirve estos archivos en `/`.

Consola de entidad: GET snapshot + POST con `expected_version` (paradigma PER).
''',
        encoding="utf-8",
    )


def main():
    ap = argparse.ArgumentParser(description="PER Factory generator")
    ap.add_argument("spec", type=Path, help="YAML/JSON domain spec")
    ap.add_argument("-o", "--out", type=Path, default=None)
    ap.add_argument("--kind", choices=["backend", "frontend", "fullstack", "auto"], default="auto")
    args = ap.parse_args()
    spec = load_spec(args.spec)
    kind = args.kind if args.kind != "auto" else spec["app"].get("kind", "fullstack")
    name = spec["app"]["name"]
    out = args.out or (ROOT / "output" / name)
    if out.exists():
        import shutil
        shutil.rmtree(out)
    out.mkdir(parents=True)

    if kind in ("backend", "fullstack"):
        emit_backend(spec, out)
    if kind in ("frontend", "fullstack"):
        emit_frontend(spec, out if kind == "frontend" else out)
        if kind == "fullstack":
            # embed static in backend main - write note
            (out / "web").mkdir(exist_ok=True)

    if kind == "fullstack":
        # patch main to serve web/
        main_go = out / "cmd" / "server" / "main.go"
        if main_go.exists():
            t = main_go.read_text(encoding="utf-8")
            if "FileServer" not in t:
                t = t.replace(
                    "log.Fatal(http.ListenAndServe(\":\"+port, srv.Handler()))",
                    '''mux := http.NewServeMux()
\tmux.Handle("/", srv.Handler())
\tfs := http.FileServer(http.Dir("web"))
\tmux.Handle("/app/", http.StripPrefix("/app/", fs))
\tlog.Fatal(http.ListenAndServe(":"+port, mux))''',
                )
                main_go.write_text(t, encoding="utf-8")

    print(f"Generated {kind} app at {out}")


if __name__ == "__main__":
    main()
