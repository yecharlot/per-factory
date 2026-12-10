# PER Factory

Fábrica de aplicaciones verticales basada en **PrismaTec Persistent Entity Runtime (PER)**.

**Toolchain requerido: Go 1.26+**. La fábrica fija una versión concreta del runtime para que cada compilación sea reproducible.

```bash
go mod download
go run ./cmd/per-factory specs/inventario.yaml -o output/inventario
```

## Integración con el runtime real

El módulo `github.com/yecharlot/PrismaTec-PER/runtime` está fijado en:

`v0.0.0-20261209122716-98c87fb3b347`

La primera frontera de integración está en `internal/perruntime`:

- Abre el `IPFSStore` real (CIDv1 + Pebble).
- Recupera la historia de un organismo por RootCID mediante `RecoverEntity`.
- Conserva separadas identidad RootCID, custodia NodeID y transporte PeerID.
- Envía propuestas a `Entity.RequestTransition`, la única ruta de commit.
- Requiere identidad autenticada del host y capacidades explícitas.
- No añade un almacén alternativo ni concede autoridad a Mind/Gene.

Ejecuta la verificación desde la raíz:

```bash
go test ./...
go test -race ./...
```

La integración aún no convierte automáticamente todos los proyectos de `output/` en aplicaciones PER. Esas salidas históricas siguen siendo prototipos y algunas conservan persistencia JSON/memoria. No deben desplegarse como aplicaciones PER productivas.

## Studio visual

```bash
go run ./cmd/studio
# http://127.0.0.1:7171
```

Studio permite editar especificaciones y generar prototipos. La integración del runtime real y de los repositorios fuente originales es un paso separado del generador YAML.

## Verticales

Los proyectos reales se incorporan desde sus repositorios fuente, preservando UI, contratos y reglas de negocio. `verticals/latati-per` ya persiste su agregado de tienda mediante transiciones reales de PER y conserva ambas interfaces web; aún no tiene paridad completa de API, autenticación ni despliegue durable, por lo que no es un release productivo.

## Límites explícitos

- PER no ofrece consenso distribuido ni resolución global de forks.
- La identidad autenticada debe proceder del mecanismo de autenticación real de cada aplicación; un rol o texto enviado por el cliente no es una credencial.
- La privacidad de bloques, gestión de claves, autorización de custodia y despliegue seguro deben configurarse explícitamente.
- Compilar no equivale a validar la seguridad ni a certificar producción.

Consulta `docs/PER-RUNTIME-INTEGRATION.md` para el contrato técnico y el plan de migración.
