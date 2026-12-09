package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func emitFrontendRich(dest string, spec *Spec) {
	theme := spec.Frontend.Theme
	if theme == "" {
		theme = "slate"
	}
	tpl := spec.Frontend.Template
	if tpl == "" {
		// heuristic
		if len(spec.Entities) > 1 {
			tpl = "catalog"
		} else if len(spec.Entities) == 1 {
			pkg := spec.Entities[0].Package
			if pkg == "" {
				pkg = snake(spec.Entities[0].Name)
			}
			if strings.Contains(pkg, "vale") || strings.Contains(pkg, "order") || strings.Contains(pkg, "job") {
				tpl = "order-flow"
			} else {
				tpl = "dashboard"
			}
		} else {
			tpl = "landing"
		}
	}
	bg, ac, muted := themeColors(theme)
	title := spec.App.Name
	if len(spec.Frontend.Pages) > 0 && spec.Frontend.Pages[0].Title != "" {
		title = spec.Frontend.Pages[0].Title
	}
	tagline := spec.App.Description
	for _, p := range spec.Frontend.Pages {
		if p.Type == "landing" && p.Tagline != "" {
			tagline = p.Tagline
		}
	}

	entitiesJSON := "[]"
	if len(spec.Entities) > 0 {
		var parts []string
		for _, e := range spec.Entities {
			pkg := e.Package
			if pkg == "" {
				pkg = snake(e.Name)
			}
			mem := strings.Join(e.Memory, ",")
			var txs []string
			for _, tr := range e.Transitions {
				txs = append(txs, fmt.Sprintf(`{"name":%q,"key":%q}`, tr.Name, strings.ToLower(tr.Name)))
			}
			parts = append(parts, fmt.Sprintf(
				`{"name":%q,"pkg":%q,"memory":%q,"transitions":[%s]}`,
				e.Name, pkg, mem, strings.Join(txs, ","),
			))
		}
		entitiesJSON = "[" + strings.Join(parts, ",") + "]"
	}

	// default actor: first role key
	defaultActor := "operator"
	for role := range spec.Auth.Roles {
		defaultActor = role
		break
	}

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="es">
<head>
<meta charset="UTF-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"/>
<meta name="theme-color" content="%s"/>
<title>%s · PER</title>
<style>
:root{
  --bg:%s; --ac:%s; --mu:%s; --card:#111827; --line:#1f2937; --tx:#f8fafc;
  --ok:#34d399; --bad:#f87171; --warn:#fbbf24;
}
*{box-sizing:border-box}
body{margin:0;font-family:ui-sans-serif,system-ui,sans-serif;background:var(--bg);color:var(--tx);min-height:100vh}
a{color:var(--ac)}
header.appbar{position:sticky;top:0;z-index:20;display:flex;gap:10px;align-items:center;justify-content:space-between;
  padding:12px 16px;background:rgba(7,11,20,.92);border-bottom:1px solid var(--line);backdrop-filter:blur(8px)}
header .brand{font-weight:800;letter-spacing:.02em}
header .pill{font-size:11px;padding:4px 8px;border-radius:999px;background:#1e293b;color:var(--mu)}
.hero{padding:48px 16px 24px;text-align:center;max-width:820px;margin:0 auto}
.hero h1{font-size:clamp(28px,5vw,44px);margin:0 0 10px}
.hero p{color:var(--mu);margin:0 auto 18px;max-width:560px;line-height:1.5}
.cta{display:inline-flex;gap:8px;flex-wrap:wrap;justify-content:center}
.btn{appearance:none;border:0;border-radius:10px;padding:11px 14px;font-weight:800;cursor:pointer;text-decoration:none;display:inline-block}
.btn-ac{background:var(--ac);color:#0b1220}
.btn-ghost{background:transparent;color:var(--tx);border:1px solid var(--line)}
.btn-ok{background:var(--ok);color:#064e3b}
.btn-bad{background:#7f1d1d;color:#fecaca}
.wrap{max-width:960px;margin:0 auto;padding:0 16px 64px}
.grid{display:grid;gap:12px;grid-template-columns:repeat(auto-fit,minmax(240px,1fr))}
.card{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:14px}
.card h3{margin:0 0 8px;font-size:15px}
.muted{color:var(--mu);font-size:13px;line-height:1.45}
label{display:block;font-size:11px;color:var(--mu);margin:10px 0 4px}
input,select,textarea{width:100%%;padding:10px;border-radius:10px;border:1px solid #243044;background:#0b1220;color:var(--tx)}
textarea{min-height:72px}
.tabs{display:flex;gap:6px;flex-wrap:wrap;margin:12px 0}
.tabs button{width:auto;padding:8px 12px;border-radius:999px;border:1px solid var(--line);background:#0b1220;color:var(--tx);font-weight:700;cursor:pointer}
.tabs button.active{background:var(--ac);color:#0b1220;border-color:transparent}
.row{display:grid;grid-template-columns:1fr 1fr;gap:10px}
@media(max-width:640px){.row{grid-template-columns:1fr}}
.stat{font-size:12px;color:var(--mu)}
.stat b{color:var(--tx)}
pre.out{background:#05080f;border:1px solid var(--line);border-radius:10px;padding:10px;font-size:11px;overflow:auto;max-height:220px}
.badge{display:inline-block;padding:2px 8px;border-radius:999px;font-size:11px;background:#1e293b}
.badge.ok{background:#064e3b;color:#a7f3d0}
.badge.warn{background:#78350f;color:#fde68a}
.field-grid{display:grid;gap:0}
.history li{margin:6px 0;color:var(--mu);font-size:12px}
footer{padding:24px 16px;text-align:center;color:var(--mu);font-size:12px;border-top:1px solid var(--line)}
.hidden{display:none}
</style>
</head>
<body>
<header class="appbar">
  <div class="brand">%s</div>
  <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
    <span class="pill" id="connPill">PER · offline?</span>
    <span class="pill">plantilla %s</span>
  </div>
</header>

<section class="hero">
  <h1>%s</h1>
  <p>%s</p>
  <div class="cta">
    <a class="btn btn-ac" href="#workbench">Abrir consola</a>
    <a class="btn btn-ghost" href="#docs">Cómo funciona</a>
  </div>
</section>

<div class="wrap">
  <div class="grid" style="margin-bottom:16px">
    <div class="card">
      <h3>Estado con reglas</h3>
      <p class="muted">Cada cambio es una transición con <code>expected_version</code>, capacidad y posibles rechazos (401/403/409/400).</p>
    </div>
    <div class="card">
      <h3>Roles</h3>
      <p class="muted">El actor va en <code>Authorization: Bearer &lt;rol&gt;</code>. Prueba distintos roles del dominio.</p>
    </div>
    <div class="card">
      <h3>Despliegue</h3>
      <p class="muted">Listo para Render: <code>go build -o bin/server ./cmd/server</code> y arranque <code>./bin/server</code>.</p>
    </div>
  </div>

  <section id="workbench" class="card">
    <h3>Workbench PER</h3>
    <p class="muted">API base vacía = mismo origen. Tras proponer, el snapshot se refresca solo.</p>
    <div class="row">
      <div>
        <label>API base</label>
        <input id="apiBase" placeholder="https://tu-app.onrender.com" value=""/>
      </div>
      <div>
        <label>Actor (Bearer / rol)</label>
        <input id="actor" value="%s"/>
      </div>
    </div>
    <div class="tabs" id="entityTabs"></div>
    <div class="row">
      <div>
        <label>ID entidad</label>
        <input id="entId" value="demo-1"/>
      </div>
      <div>
        <label>Transición</label>
        <select id="tx"></select>
      </div>
    </div>
    <label>Campos (memoria del dominio)</label>
    <div id="fields" class="field-grid"></div>
    <label>Payload JSON (avanzado)</label>
    <textarea id="payload">{}</textarea>
    <div class="cta" style="margin-top:12px;justify-content:flex-start">
      <button type="button" class="btn btn-ghost" onclick="loadSnap()">GET snapshot</button>
      <button type="button" class="btn btn-ac" onclick="propose()">POST proponer transición</button>
      <button type="button" class="btn btn-ok" onclick="fillFromFields()">Sincronizar JSON desde campos</button>
    </div>
    <p class="stat">Versión local: <b id="ver">0</b> · Último HTTP: <b id="http">—</b></p>
    <label>Snapshot</label>
    <pre class="out" id="snap">{}</pre>
    <label>Respuesta</label>
    <pre class="out" id="out"></pre>
    <label>Historial de esta sesión</label>
    <ul class="history" id="hist"></ul>
  </section>

  <section id="docs" class="card" style="margin-top:14px">
    <h3>Contrato PER de esta app</h3>
    <p class="muted">No es un LLM ni un CRUD libre. El backend solo avanza si el actor tiene capacidad, la versión coincide y las invariantes pasan.</p>
    <pre class="out" id="contract"></pre>
  </section>
</div>

<footer>Generado por PER Factory · plantilla <b>%s</b> · %s</footer>

<script>
const ENTITIES = %s;
const TPL = %q;
let current = 0;
window.__ver = 0;

function $(id){ return document.getElementById(id); }
function base(){ return ($('apiBase').value || location.origin).replace(/\/$/,''); }
function logHist(msg){
  const li = document.createElement('li');
  li.textContent = new Date().toLocaleTimeString() + ' · ' + msg;
  $('hist').prepend(li);
}

function renderTabs(){
  const el = $('entityTabs');
  if(!ENTITIES.length){ el.innerHTML = '<span class="muted">Sin entidades (frontend-only)</span>'; return; }
  el.innerHTML = ENTITIES.map(function(e,i){ return '<button type="button" class="'+(i===current?'active':'')+'" onclick="selectEntity('+i+')">'+(e.name||'')+'</button>'; }).join('');
  selectEntity(current);
}

function selectEntity(i){
  current = i;
  document.querySelectorAll('#entityTabs button').forEach((b,idx)=>b.classList.toggle('active', idx===i));
  const e = ENTITIES[i];
  if(!e) return;
  $('tx').innerHTML = (e.transitions||[]).map(function(t){ return '<option value="'+t.key+'">'+t.name+'</option>'; }).join('') || '<option value="">—</option>';
  const mem = (e.memory||'').split(',').map(s=>s.trim()).filter(Boolean);
  $('fields').innerHTML = mem.map(function(k){ return '<label>'+k+'</label><input data-k="'+k+'" id="f_'+k+'" placeholder="'+k+'"/>'; }).join('');
  // sensible defaults
  if($('f_quantity')) $('f_quantity').value = '1';
  if($('f_amount')) $('f_amount').value = '100';
  if($('f_currency')) $('f_currency').value = 'CUP';
  if($('f_status')) $('f_status').value = '';
  $('contract').textContent = JSON.stringify(e, null, 2);
}

function fillFromFields(){
  const payload = {};
  document.querySelectorAll('#fields input').forEach(inp=>{
    if(inp.value !== '') payload[inp.dataset.k] = inp.value;
  });
  $('payload').value = JSON.stringify(payload, null, 2);
  return payload;
}

async function ping(){
  try{
    const r = await fetch(base() + '/health');
    if(r.ok){ $('connPill').textContent = 'PER · en línea'; $('connPill').style.color = 'var(--ok)'; }
    else { $('connPill').textContent = 'PER · health '+r.status; }
  }catch{ $('connPill').textContent = 'PER · sin conexión API'; }
}

async function loadSnap(){
  if(!ENTITIES.length) return;
  const e = ENTITIES[current];
  const id = $('entId').value;
  const r = await fetch(base() + '/api/' + e.pkg + '/' + id);
  const text = await r.text();
  $('http').textContent = r.status;
  $('snap').textContent = text;
  try{
    const j = JSON.parse(text);
    window.__ver = j.version || 0;
    $('ver').textContent = window.__ver;
    if(j.data){
      Object.keys(j.data).forEach(k=>{
        const inp = document.getElementById('f_'+k);
        if(inp) inp.value = j.data[k];
      });
      fillFromFields();
    }
  }catch{}
  logHist('GET '+e.pkg+'/'+id+' → '+r.status);
}

async function propose(){
  if(!ENTITIES.length){ $('out').textContent='Sin entidades'; return; }
  const e = ENTITIES[current];
  const id = $('entId').value;
  const tx = $('tx').value;
  const actor = $('actor').value;
  let payload;
  try{ payload = JSON.parse($('payload').value||'{}'); }
  catch{ $('out').textContent='JSON inválido'; return; }
  // merge fields
  payload = Object.assign(fillFromFields(), payload);
  const r = await fetch(base() + '/api/' + e.pkg + '/' + id + '/' + tx, {
    method:'POST',
    headers:{
      'Content-Type':'application/json',
      'Authorization':'Bearer '+actor
    },
    body: JSON.stringify({ expected_version: window.__ver||0, payload })
  });
  const text = await r.text();
  $('http').textContent = r.status;
  $('out').textContent = r.status+' '+text;
  logHist('POST '+e.pkg+'/'+id+'/'+tx+' → '+r.status);
  if(r.ok) loadSnap();
}

renderTabs();
ping();
fillFromFields();
</script>
</body>
</html>
`, bg, esc(title), bg, ac, muted, esc(title), esc(tpl), esc(title), esc(tagline), esc(defaultActor), esc(tpl), esc(spec.App.Name), entitiesJSON, tpl)

	write(filepath.Join(dest, "web", "index.html"), html)
	readme := filepath.Join(dest, "README.md")
	writeIfMissing(readme, fmt.Sprintf("# %s\n\nUI plantilla **%s** generada por PER Factory.\n\n```bash\ngo run ./cmd/server\n```\n\nAbre `/app/`.\n", spec.App.Name, tpl))
}

func themeColors(theme string) (bg, ac, mu string) {
	switch theme {
	case "indigo":
		return "#0b1020", "#818cf8", "#94a3b8"
	case "violet":
		return "#140a1f", "#c084fc", "#a3a3a3"
	default:
		return "#070b14", "#38bdf8", "#94a3b8"
	}
}

func writeIfMissing(path, content string) {
	if _, err := os.Stat(path); err == nil {
		return
	}
	write(path, content)
}
