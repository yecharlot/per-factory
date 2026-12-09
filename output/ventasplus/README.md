# ventasplus (PER Factory)

Publicacion y gestion de ofertas para gestores (VentasPlus) bajo PER

## Run

```bash
go run ./cmd/server
```

- GET /health
- GET /api/{entity}/{id}
- POST /api/{entity}/{id}/{transition}  body: {"expected_version":0,"payload":{...}}
- Auth: Authorization: Bearer <role>
- UI: /app/

## Render

See render.yaml
