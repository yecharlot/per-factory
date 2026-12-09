# PER Factory

Fábrica de verticales bajo la filosofía **PrismaTec PER** (Persistent Entity Runtime).

**Solo Go** — sin Python:

```bash
go run ./cmd/per-factory specs/inventario.yaml -o output/inventario
cd output/inventario && go run ./cmd/server
```

Diseñas el dominio en YAML → el generador emite backend, frontend o fullstack enlazados:
roles, propuestas con `expected_version`, UI, `render.yaml` para Render.


## Studio visual (recomendado)

No hace falta editar YAML a mano:

```bash
go run ./cmd/studio
# http://127.0.0.1:7171
```

- Carga plantillas: Inventario, ValesPlus, La Tati, NEXO, Landing
- Edita entidades, roles y transiciones en el panel
- **Generar app** escribe en `output/<nombre>`
- Luego: `cd output/<nombre> && go run ./cmd/server`

### Verticales preset (inspirados en tus repos)

| Preset | Inspiración | Output ejemplo |
|--------|-------------|----------------|
| inventario | smart-wms | `output/inventario` |
| valesplus | ValesPlus / PrismaTec | `output/valesplus` |
| latati-catalog | Latati / Gestion-Latati | `output/latati-catalog` |
| nexo-home | NexoWork | `output/nexo-home` |
| landing-saas | marketing | `output/landing-saas` |

CLI equivalente:

```bash
go run ./cmd/per-factory specs/verticals/valesplus.yaml -o output/valesplus
```


## Requisitos

- Go 1.22+

```bash
go mod download   # resuelve gopkg.in/yaml.v3
```

## Uso

```bash
# Fullstack (API + /app UI)
go run ./cmd/per-factory specs/inventario.yaml -o output/inventario
go run ./cmd/per-factory specs/pagos-campo.yaml -o output/pagos-campo

# Solo frontend / landing
go run ./cmd/per-factory specs/landing-saas.yaml -o output/landing-saas -kind frontend

# Atajo
./tools/new-vertical.sh specs/inventario.yaml
```

### Auth (dev)

`Authorization: Bearer <rol>` — el rol es la clave en `auth.roles` del YAML.

### API generada

| Método | Ruta | Notas |
|--------|------|--------|
| GET | `/health` | liveness |
| GET | `/api/{entity}/{id}` | `{version,data}` |
| POST | `/api/{entity}/{id}/{transition}` | body `expected_version` + `payload` |
| GET | `/app/` | UI estática |

Errores: `401` / `403` / `409` (stale) / `400` (invariante).

## Spec de dominio

Ver `specs/*.yaml`. Campos:

- `app.kind`: `backend` | `frontend` | `fullstack`
- `auth.roles`
- `entities[]` — memory, transitions, invariants
- `ai_modules[]` — proponentes opcionales (no comitean)
- `frontend.pages[]` — `landing`, `dashboard`, `entity_console`, `pricing`

## Producción (Render)

Cada app en `output/<nombre>/render.yaml`:

```yaml
buildCommand: go build -o bin/server ./cmd/server
startCommand: ./bin/server
```

Sube esa carpeta como servicio Go (root directory = la app generada).

## PrismaTec-PER real

El esqueleto usa store en memoria compatible en forma.
Para evidencia causal y outbox de producción, sustituye `internal/persist` por adaptadores de
`github.com/yecharlot/PrismaTec-PER/runtime`.

## Estructura

```
cmd/per-factory/   # generador (Go)
specs/             # dominios YAML
output/            # apps generadas
tools/             # new-vertical.sh
docs/
```

## Studio: apps generadas y deploy Render

```bash
export RENDER_API_KEY=rnd_xxx          # token Render
export RENDER_OWNER_ID=tea-xxx         # opcional
export PER_FACTORY_REPO=https://github.com/yecharlot/per-factory

go run ./cmd/studio
# http://127.0.0.1:7171 → pestaña "Apps generadas"
```

Desde el Studio puedes:

1. Ver todas las apps en `output/`
2. **Desplegar / actualizar en Render** (crea servicio Go con `rootDir=output/<app>`)
3. Abrir la **URL de producción** y `/app/`

Importante: el código de `output/<app>` debe estar en `main` de GitHub para que Render construya.

## Verticales reales (UI original + lógica PER)

No son la consola genérica del generador. Viven en `verticals/`:

| Vertical | Ruta | Estado |
|----------|------|--------|
| **La Tati** | `verticals/latati-per` | UI original Latati + API `/api/latati/*` + stock/pedidos/chat persistentes |

```bash
cd verticals/latati-per
go run ./cmd/server
# http://localhost:8080/
```

Los presets del generador (`output/*`) siguen siendo plantillas de dominio PER para prototipar.
Los **clones reales** se van incorporando uno a uno en `verticals/`.
