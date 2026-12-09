# PER Factory

Fábrica de verticales sobre la filosofía **PrismaTec PER** (Persistent Entity Runtime).

Diseñas el **dominio** en YAML → el generador emite backend, frontend o fullstack **ya enlazados**:
auth por roles, propuestas con `expected_version`, consola web, `render.yaml` para producción.

La complejidad del motor queda detrás. Tú diseñas entidades, capacidades, transiciones e invariantes.

## Requisitos

- Python 3.10+
- `pip install pyyaml`
- Go 1.22+ (para compilar apps generadas)

## Uso rápido

```bash
# Generar vertical fullstack de ejemplo
python3 generator/generate.py specs/inventario.yaml -o output/inventario

cd output/inventario
go run ./cmd/server
# API :8080  ·  UI estática en /app/
```

```bash
# Solo frontend (landing)
python3 generator/generate.py specs/landing-saas.yaml -o output/landing-saas --kind frontend
```

```bash
# Pagos de campo
python3 generator/generate.py specs/pagos-campo.yaml -o output/pagos-campo
```

### Auth de desarrollo

Header: `Authorization: Bearer <rol>`

Ejemplo inventario: `clerk` tiene `inventory.write`.

### API generada

- `GET /health`
- `GET /api/{entity}/{id}` → `{ version, data }`
- `POST /api/{entity}/{id}/{transition}`  
  Body: `{ "expected_version": 0, "payload": { ... } }`  
  Errores: `401` / `403` / `409` stale / `400` invariante

## Spec de dominio

Ver `specs/*.yaml` y `schema/domain.schema.json`.

Campos clave:

- `app.kind`: `backend` | `frontend` | `fullstack`
- `auth.roles`: mapa rol → capacidades
- `entities[]`: memoria, transitions, invariants, capabilities
- `ai_modules[]` (opcional): proponentes que **no comitean**
- `frontend.pages[]`: `landing`, `dashboard`, `entity_console`, `pricing`

## IA al estilo PER (opcional)

Los módulos en `ai_modules` se registran como **proponentes**:
sugieren transiciones estructuradas; no escriben memoria.
La app puede omitirlos (`ai_modules: []`).

## Producción (Render)

Cada app generada incluye `render.yaml`:

- build: `go build -o bin/server ./cmd/server`
- start: `./bin/server`
- `PORT` inyectado por la plataforma

Sube la carpeta generada (`output/<app>`) como servicio web Go, o monorepo con root dir apuntando a esa carpeta.

## Relación con PrismaTec-PER

Este factory genera un **esqueleto compatible en forma** (versión, auth, invariantes, propuestas).
Para producción fuerte, sustituye `internal/persist` por adaptadores reales de:

`github.com/yecharlot/PrismaTec-PER/runtime`

(`RequestTransition`, `AtomicOutboxPersister`, evidencia causal).

## Estructura

```
per-factory/
  schema/           # contrato del spec
  specs/            # dominios de ejemplo
  generator/        # generate.py
  templates/        # (extensible)
  output/           # apps generadas (gitignored si prefieres)
  tools/            # atajos
  docs/
```

## Licencia

Uso interno / alineado a los proyectos yecharlot PrismaTec.
