# La Tati · vertical en migración a PrismaTec-PER

Las dos interfaces se conservan desde los repositorios públicos `yecharlot/Latati` y `yecharlot/Gestion-Latati`: tienda en `/` y gestión en `/gestion/`. Sus commits de origen y transformaciones están fijados en `sources/latati.lock.yaml`. El módulo Go de este vertical ahora depende directamente de PrismaTec-PER y persiste el agregado de tienda mediante `IPFSStore`, `RecoverEntity` y `Entity.RequestTransition`.

## Persistencia PER incorporada

- RootCID estable del agregado: `root:latati:shop:default`.
- Productos, pedidos, conversaciones y sus versiones se serializan dentro del estado de un único organismo de tienda.
- La reserva de stock y la creación del pedido forman parte de la misma transición PER.
- Cada confirmación pasa por la ruta única `RequestTransition`; PER escribe el registro causal y el outbox atómicamente.
- Al reiniciar, el backend recupera estado e historial desde bloques CID respaldados por Pebble.
- Ya no se crea un catálogo ficticio al iniciar una tienda vacía.
- Si existe el antiguo `latati-per.json` y el RootCID aún no tiene historial, se importa una sola vez a PER. El archivo original se conserva intacto. Se puede indicar otra ruta con `LATATI_LEGACY_JSON_PATH`. `PER_DATA_DIR` conserva el significado antiguo de directorio de datos y el runtime usa su subdirectorio `per`; para fijar directamente el directorio Pebble se usa `PER_STORE_DIR`.
- Si una transición falla, el adaptador restaura las estructuras en memoria al último snapshot confirmado.
- CORS permite solo orígenes enumerados en `LATATI_ALLOWED_ORIGINS`; una lista vacía rechaza preflight cross-origin.
- La administración exige `LATATI_ADMIN_TOKEN` configurado en el servidor y compara el token en tiempo constante. Un prefijo Bearer no basta.

## Ejecución local

Requiere Go 1.26+.

```bash
cd verticals/latati-per
export PER_STORE_DIR=/ruta/persistente/latati-per
export LATATI_ADMIN_TOKEN='secreto-generado-fuera-del-repositorio'
export LATATI_ALLOWED_ORIGINS='https://tu-tienda.example,https://tu-gestion.example'
go mod download
go test ./...
go test -race ./...
go run ./cmd/server
```

No reutilices un directorio Pebble desde dos procesos simultáneamente. En despliegue, `PER_DATA_DIR` debe apuntar a un volumen persistente y protegido. Un filesystem efímero no satisface la promesa de recuperación tras redeploy.

## Estado: integración de runtime, no release productivo

El backend de esta carpeta es una base de migración, no la implementación completa del backend original de La Tati. Los repositorios fuente publicados contienen principalmente la interfaz web estática; el backend que usa la UI en producción vive fuera de esos dos árboles públicos. La matriz exacta de rutas faltantes está en `../../docs/LATATI-SOURCE-PARITY.md`.

El blueprint Render está marcado como `latati-per-preview` en plan gratuito: sirve para validar build/rutas, pero su filesystem es efímero y no garantiza recuperación tras redeploy. No almacenar datos reales allí. Para producción se necesita un volumen persistente y configurar `PER_STORE_DIR`, `LATATI_ADMIN_TOKEN` y `LATATI_ALLOWED_ORIGINS` en el entorno.

No desplegar como sustituto productivo hasta completar paridad de API, autenticación real, gestión de fotos/archivos, perfiles, intereses, eventos, administración de pedidos y chats, y pruebas end-to-end contra la UI original.
