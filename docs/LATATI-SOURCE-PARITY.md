# La Tati — contratos observados y paridad PER

## Fuentes y alcance

- `yecharlot/Latati` y `yecharlot/Gestion-Latati` contienen las interfaces estáticas preservadas en `verticals/latati-per/web`.
- Los dos repositorios no contienen el backend completo ni sus reglas internas. La lógica se está reconstruyendo desde los contratos que las UIs consumen; no se afirma equivalencia con un backend no disponible.
- La vertical no necesita un backend Cloudflare externo. El proceso Go puede alojarse en Render y Cloudflare puede operar como DNS/proxy/CDN. La autoridad del estado es PrismaTec-PER.

## Contratos del frontend cubiertos

### Tienda pública
- `GET /catalog`, `GET /product/{id}`
- `POST /order`, `GET /order/{id}?thread=...`, `GET /orders?thread=...`
- `POST /order/{id}/status` para cancelar únicamente el pedido propio mientras está solicitado
- `GET|POST /chat` por hilo
- `POST /interest` para productos sin precio/disponibilidad
- `GET /photo/{id}`, `GET /events`

### Gestión
- `POST /gestor/login`
- `GET|POST /gestor/products`
- `POST /gestor/products/{id}/soldout|restore|delete|photo`
- `GET /orders` (requiere sesión)
- `POST /order/{id}/status|delete` (requiere sesión)
- `POST /gestor/orders-seen`
- `GET|POST /gestor/interests`
- `GET /threads`, `POST /gestor/chat-clear`
- `GET|POST /chat` por hilo; el emisor `gestor` requiere sesión
- `GET /profile`, `POST /gestor/profile`
- `POST /gestor/reset`
- `GET /photo/{id}`, `GET /events`

## Lógica de negocio implementada

- Catálogo y productos: lectura pública, alta/edición protegida, agotado, restauración y archivo lógico.
- Pedidos: carrito multi-producto, validación de productos, precios, moneda homogénea, cantidades y modalidad de entrega.
- Inventario: cuando un producto tiene stock explícito, la reserva de todas las líneas y la creación del pedido ocurren en una sola transición del agregado PER.
- Ciclo de pedido: `requested → pending → ready → delivered`; cancelación desde estados permitidos. La cancelación devuelve stock reservado una sola vez.
- Autoridad del cliente: el hilo funciona como credencial portadora; solo puede cancelar un pedido propio en estado `requested`. La gestión global requiere sesión.
- Intereses: se aceptan para productos sin precio/no disponibles, con deduplicación por producto e hilo.
- Chat: el cliente no puede falsificar el rol `gestor`; las respuestas de gestión requieren token válido.
- Fotos: carga de imagen limitada y validada por firma detectada; se conserva el tipo MIME dentro del estado PER.
- Perfil, reset confirmado, marcado de pedidos vistos, listado de hilos y limpieza de conversaciones.
- CORS: rechaza orígenes cruzados no permitidos en todos los métodos y conserva las peticiones same-origin.

## Arquitectura de persistencia

- RootCID: `root:latati:shop:default`.
- El módulo consume el runtime real `github.com/yecharlot/PrismaTec-PER/runtime`.
- `IPFSStore`, `RecoverEntity` y `Entity.RequestTransition` son el límite durable.
- Productos, stock, pedidos, chats, intereses, perfil, fotos y metadatos de gestión viven en un único agregado para conservar atomicidad entre inventario y pedido.
- La migración desde `latati-per.json` es idempotente y conserva intacto el archivo de origen.
- Los tests cubren recuperación, stock, pedidos de varias líneas, cancelación/stock liberado, sesión de gestión, autoridad de chat, fotos y CORS.

## Límites aún abiertos

- No hay backend original verificable; algunas reglas comerciales se han definido explícitamente a partir de la UI y se deben validar con el negocio antes de producción.
- La sesión HMAC expira a las 12 horas, pero todavía no hay revocación individual ni limitación de intentos del PIN.
- Los hilos de cliente son credenciales portadoras, no identidad verificada.
- `/events` mantiene SSE y emite señales de refresco cada 15 segundos; no existe todavía un bus de eventos de dominio con notificaciones inmediatas.
- Fotos se guardan dentro del estado agregado PER; falta evaluar el coste de agregados grandes y migrar a objetos de contenido direccionado independientes si el volumen lo requiere.
- Falta prueba end-to-end completa de ambas UIs, carga/estrés, restauración de backup y prueba de recuperación después de redeploy.
- La paridad visual no implica paridad exacta con reglas de un backend original no disponible.

## Despliegue

El blueprint Render sigue en plan gratuito y no declara volumen persistente. Ese filesystem es efímero y no debe alojar datos reales de PER. Producción requiere un volumen durable montado en `PER_STORE_DIR`, secretos de servidor (`LATATI_ADMIN_PIN`, `LATATI_ADMIN_TOKEN`) y prueba de recuperación tras reinicio/redeploy. Cloudflare puede estar delante como proxy/DNS/CDN, pero no reemplaza el almacenamiento durable ni la autoridad de PER.

## Criterio de release

No declarar La Tati productiva hasta completar las pruebas end-to-end, seguridad de sesión, límites de almacenamiento/fotos, recuperación desde volumen persistente, validación comercial de reglas inferidas y revisión final de todos los contratos de ambas UIs.
