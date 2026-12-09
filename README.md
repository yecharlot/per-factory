# PER Factory

Fábrica de verticales bajo la filosofía **PrismaTec PER** (Persistent Entity Runtime).

**Solo Go** — sin Python:

```bash
go run ./cmd/per-factory specs/inventario.yaml -o output/inventario
cd output/inventario && go run ./cmd/server
```

Diseñas el dominio en YAML → el generador emite backend, frontend o fullstack enlazados:
roles, propuestas con `expected_version`, UI, `render.yaml` para Render.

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
