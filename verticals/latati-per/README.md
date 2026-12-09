# La Tati · vertical en migración a PrismaTec-PER

Las interfaces de tienda y gestión se conservan desde `yecharlot/Latati` y `yecharlot/Gestion-Latati`. La lógica de aplicación se está reconstruyendo dentro de este vertical; no depende de un backend Cloudflare o Render preexistente. Render es solo un posible host del proceso Go. Cloudflare puede aportar DNS/proxy/CDN, pero no es la autoridad de datos ni ejecuta la lógica de negocio de esta implementación.

## Arquitectura y persistencia

- RootCID estable del agregado: `root:latati:shop:default`.
- PrismaTec-PER es el límite de transición, persistencia y recuperación. El vertical utiliza `IPFSStore`, `RecoverEntity` y `Entity.RequestTransition`.
- Productos, stock, pedidos, conversaciones, intereses, perfil, fotos y marcadores de gestión se guardan en el estado del organismo de tienda.
- La reserva de stock y la creación del pedido se confirman en una única transición PER.
- Al reiniciar, se recupera el agregado desde bloques CID respaldados por Pebble.
- No se crea un catálogo ficticio al iniciar una tienda vacía.
- El antiguo `latati-per.json` se importa una sola vez si el RootCID no tiene historial; el original no se modifica.
- Si una transición falla, el adaptador restaura la memoria al snapshot confirmado.
- La lista CORS se restringe mediante `LATATI_ALLOWED_ORIGINS`.

## Contratos incorporados en esta fase

- Sesión de gestión: `POST /gestor/login`, PIN configurado en servidor y token HMAC firmado con expiración de 12 horas.
- Productos: listado/creación/edición y acciones `soldout`, `restore`, `delete` (borrado lógico).
- Fotos de producto: carga multipart en `/gestor/products/{id}/photo` y lectura pública en `/photo/{id}`.
- Pedidos: carrito multi-producto con cálculo de líneas/total, moneda homogénea, validación de precio/disponibilidad y reserva de stock en una transición; cancelación libera el stock una sola vez. Estados: `requested → pending → ready → delivered`, con cancelación desde estados permitidos. La clientela solo puede cancelar su propio pedido mientras siga solicitado; listado global y administración requieren sesión.
- Intereses: alta pública solo para productos no disponibles/sin precio, idempotente por combinación hilo/producto; gestión, marcado, borrado y limpieza protegidos.
- Chat: lectura/escritura por hilo; el rol `gestor` solo se acepta con sesión válida, el resto de mensajes se registra como cliente. Listado de hilos y limpieza protegidos.
- Perfil público y edición de gestión.
- Marcado de pedidos vistos y reset confirmado de pedidos/chats/intereses.
- `/events` mantiene una conexión SSE y emite señales de refresco cada 15 segundos; no es todavía un bus de eventos de dominio.

La sesión requiere ambos secretos del lado servidor: `LATATI_ADMIN_PIN` y `LATATI_ADMIN_TOKEN`. El segundo debe tener al menos 32 caracteres aleatorios. Nunca incrustar estos secretos en HTML o JavaScript. Las operaciones administrativas no deben confiar en que el cliente o la UI oculten botones.

## Ejecución local

Requiere Go 1.26+.

```bash
cd verticals/latati-per
export PER_STORE_DIR=/ruta/persistente/latati-per
export LATATI_ADMIN_PIN='PIN-secreto'
export LATATI_ADMIN_TOKEN='secreto-aleatorio-de-al-menos-32-caracteres'
export LATATI_ALLOWED_ORIGINS='https://tu-dominio.example'
go mod download
go test ./...
go test -race ./...
go vet ./...
go run ./cmd/server
```

No abras un mismo directorio Pebble desde dos procesos simultáneamente. El directorio PER debe residir en almacenamiento persistente y protegido.

## Backup y restauración PER

La gestión dispone de **Descargar respaldo PER**, que solicita `GET /api/latati/gestor/backup` con la sesión HMAC de gestión. El endpoint exporta el almacén lógico completo mediante `IPFSStore.ExportBackup`, devuelve un archivo JSON con manifiesto SHA-256 y evita el almacenamiento en caché. No expone una ruta pública ni acepta descargas sin autenticación.

El archivo contiene el historial causal y el outbox, además de los datos de tienda y fotos. Trátalo como información sensible: cifra la copia fuera del servidor, restringe el acceso y conserva al menos una copia fuera del disco de ejecución.

### Restaurar una copia

La restauración es una operación **offline**, no una ruta HTTP. Detén primero el servidor La Tati y ejecuta:

```bash
cd verticals/latati-per
go run ./cmd/restore -backup /ruta/segura/latati-per-backup.json -target "$PER_STORE_DIR"
```

Si `PER_STORE_DIR` no está definido, el comando usa la misma ruta por defecto que el servidor (`PER_DATA_DIR/per` o `data/per`). El comando:

1. Crea un directorio de staging junto al destino.
2. Llama a `IPFSStore.RestoreBackup` y verifica el archivo, los CID, la historia y el outbox.
3. Recupera el RootCID `root:latati:shop:default` y valida el agregado de tienda.
4. Reemplaza el directorio de destino mediante dos renombrados en el mismo filesystem; si falla la instalación, intenta devolver el almacén anterior a su ruta original.
5. Conserva el almacén anterior como `<PER_STORE_DIR>.pre-restore-<timestamp>` para rollback manual.

El staging debe estar en el mismo filesystem que el destino (el comando lo crea en su directorio padre). No ejecutes la restauración mientras el servidor u otro proceso mantenga abierto el almacén Pebble. No borres el directorio `.pre-restore-*` hasta verificar la tienda restaurada y conservar una copia de seguridad independiente.

Pruebas de integración cubren descarga autenticada, restauración de productos/pedidos, validación del agregado y conservación del almacén previo. La descarga no implica que exista una copia externa: la custodia y la transferencia fuera del servidor son responsabilidad operativa.

## Estado

La lógica principal de gestión y cliente está en construcción y ya tiene cobertura de pruebas de integración PER. No declarar todavía paridad total ni release productivo: falta completar y probar el contrato de pedidos/estados contra todos los caminos de la UI, publicación de eventos SSE en tiempo real, reglas de expiración/retención, límites de archivos, recuperación ante fallos y pruebas end-to-end de ambos frontends.

El blueprint Render ahora define un servicio `starter` con disco persistente de 1 GB en `/var/data` y `PER_STORE_DIR=/var/data/per`. El proceso valida al arrancar la configuración de producción y falla cerrado si faltan disco, secretos o un origen HTTPS exacto. El servicio debe mantenerse en una sola instancia: el disco Render no se comparte entre instancias y no permite escalar horizontalmente. Cloudflare queda como DNS/proxy/WAF opcional, nunca como autoridad de datos. Consulta [CLOUDFLARE-RENDER.md](CLOUDFLARE-RENDER.md) para el procedimiento completo y las pruebas de recuperación. Cloudflare no sustituye el almacenamiento durable PER.
