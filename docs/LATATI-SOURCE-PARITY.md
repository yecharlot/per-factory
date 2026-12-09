# La Tati — auditoría de paridad con las fuentes originales

## Fuentes inspeccionadas

- `yecharlot/Latati`, rama `main`: contiene `index.html`, `config.js`, icono y archivos de publicación estática.
- `yecharlot/Gestion-Latati`, rama `main`: contiene la interfaz de gestión estática y configuración.
- Ambos frontends apuntan a un backend externo. Ninguno de esos dos árboles contiene el backend completo ni sus reglas de negocio.

Conclusión: la UI puede preservarse desde esos repositorios, pero no se puede afirmar que se haya importado el backend original. La migración de negocio debe contrastarse con el backend desplegado o con su repositorio fuente real.

## Contratos observados en el frontend

### Tienda pública

- `GET /catalog`
- `GET /product/{id}`
- `POST /order`
- `GET /order/{id}`
- `GET /orders?thread=...`
- `GET|POST /chat?thread=...` y `/chat`
- `POST /interest`
- `GET /photo/{id}`
- `GET /events`

### Gestión

- `POST /gestor/login`
- `GET|POST /gestor/products`
- `GET|PATCH|DELETE /gestor/products/{id}`
- `GET /orders`
- `POST /gestor/orders-seen`
- `GET|POST|PATCH /order/{id}`
- `GET /gestor/interests`
- `GET /threads`
- `POST /gestor/chat-clear`
- `GET|POST /chat?thread=...`
- `GET|POST /profile`
- `POST /gestor/reset`
- `GET|POST /gestor/profile`
- `GET /events`
- `GET /photo/{id}`

## Estado del backend de migración

Rutas presentes en `verticals/latati-per/internal/api/latati.go`:

- `GET /health`
- `GET /catalog`
- `GET /product/{id}`
- `POST /order`
- `GET|POST|PATCH /order/{id}`
- `GET /orders`
- `POST /interest` (actualmente solo eco, no persistencia de interés)
- `GET|POST /chat`
- `POST /admin/product` (ruta nueva, no coincide con la ruta original de gestión)

Todavía faltan las rutas de foto, eventos, login, administración de productos, órdenes vistas, intereses de gestión, listado/limpieza de threads, perfiles y reset. Los métodos y formatos de respuesta también deben validarse contra el backend real, no solo contra los nombres de ruta.

## Persistencia y atomicidad

El estado del catálogo, pedidos y chats está contenido en un organismo agregado PER. La creación de un pedido con reserva de inventario se confirma en una sola transición del agregado. Esto elimina la división entre un decremento de stock y una escritura de pedido en dos stores independientes.

Los tests actuales cubren:
- recuperación de productos, pedidos y chats después de cerrar y reabrir el runtime;
- historial causal PER después de recuperar;
- creación de pedido y decremento de stock en un mismo commit;
- rechazo de pedidos sin stock sin modificar el estado;
- rechazo de escritura administrativa sin token configurado.

Esto valida el adaptador y el subconjunto de API implementado, no la paridad total de La Tati.

## Hallazgo de seguridad en el frontend fuente

La interfaz de gestión publicada contiene un PIN fijo incrustado en JavaScript del cliente. Cualquier secreto entregado al navegador es recuperable por los usuarios y no puede servir como credencial de producción.

Acciones necesarias antes de cualquier despliegue:
1. Rotar inmediatamente ese PIN en el backend real y revocar sesiones/tokens emitidos con él.
2. Eliminar el PIN del frontend y solicitarlo mediante un flujo de autenticación seguro.
3. Mantener secretos solo en el entorno del servidor; no incluirlos en HTML, JavaScript, configuración pública ni repositorios.
4. Usar sesiones/token con expiración, revocación y protección contra fuerza bruta.
5. Restringir CORS a los orígenes reales y proteger todas las rutas de gestión, no solo la escritura de producto.

El backend de migración ya falla cerrado en `/admin/product` si `LATATI_ADMIN_TOKEN` no está configurado, pero aún no implementa el flujo `/gestor/login` ni la autorización completa de las rutas originales.

## Despliegue

El `render.yaml` heredado usa un servicio Go en plan gratuito y no declara un disco persistente. Ese filesystem no debe considerarse almacenamiento durable para Pebble. Antes de desplegar hay que definir explícitamente un volumen persistente o una infraestructura de disco durable, fijar `PER_DATA_DIR` a ese volumen y probar recuperación tras redeploy.

## Criterio de cierre

La Tati solo estará lista para release cuando:
- se recupere el backend fuente original o su contrato completo verificable;
- todas las rutas y payloads de ambas interfaces estén cubiertos;
- las operaciones sensibles tengan autorización real;
- fotos, eventos, intereses, perfiles, reset y gestión de pedidos/chat estén migrados;
- pruebas end-to-end recorran las dos interfaces;
- recuperación tras reinicio/redeploy funcione desde el volumen persistente;
- CI pase tests, race detector y vet tanto para Factory como para el módulo anidado.
