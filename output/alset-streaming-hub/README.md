# alset-streaming-hub (PER Factory)

Alset Streaming Hub — salas y sesiones de transmisión bajo PER (control de estado; media en capa edge)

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
