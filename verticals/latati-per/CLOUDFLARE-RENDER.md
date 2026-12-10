# Despliegue La Tati: PrismaTec-PER + Render + Cloudflare

## Topología

```text
Navegador
   |
   | HTTPS / dominio propio
   v
Cloudflare DNS (+ proxy/WAF opcional)
   |
   | HTTPS al origen
   v
Render Web Service (una instancia)
   |
   +-- UI pública y gestión estáticas
   +-- API /api/latati/*
   +-- PrismaTec-PER runtime
          |
          +-- IPFSStore
          +-- Pebble en disco persistente /var/data/per
          +-- RootCID root:latati:shop:default
```

**PER es la autoridad única del estado y de las transiciones.** Cloudflare no aloja reglas de negocio ni datos transaccionales. Render ejecuta el proceso Go y proporciona el volumen persistente. No se usa Cloudflare Workers, D1, KV o R2 como sustituto de PER.

## 1. Render

El blueprint `render.yaml` configura:
- Web service Go en plan `starter` (el disco persistente requiere un servicio de pago).
- `rootDir: verticals/latati-per`.
- Health check `/health`.
- Disco SSD persistente de 1 GB montado en `/var/data`.
- `PER_STORE_DIR=/var/data/per`.
- Una única instancia: Pebble/PER no debe abrir el mismo directorio desde procesos concurrentes ni escalar horizontalmente con este disco.
- `LATATI_ENV=production`: el proceso falla al arrancar si falta el disco configurado, el PIN, el token de al menos 32 caracteres o un origen HTTPS exacto.

### Configurar secretos

Al crear/sincronizar el Blueprint, Render solicitará los valores `sync: false`. Configurar en el Dashboard:
- `LATATI_ADMIN_PIN`: PIN nuevo, no reutilizar el PIN que estuvo incrustado en el frontend fuente.
- `LATATI_ADMIN_TOKEN`: secreto aleatorio de al menos 32 caracteres; nunca publicarlo.
- `LATATI_ALLOWED_ORIGINS`: origen exacto de la tienda, por ejemplo `https://tienda.tudominio.com`. No usar comodines, rutas ni separar por espacios. Se admiten varios orígenes HTTPS separados por comas.

Render inyecta `PORT`; el servidor escucha ese puerto. El health check confirma que el proceso HTTP está vivo; no sustituye una prueba de recuperación PER.

### Operación y límites del disco

- Mantener una sola instancia y no ejecutar tareas de mantenimiento que abran el mismo directorio Pebble mientras el servicio esté activo.
- El disco conserva datos entre reinicios y despliegues, pero no habilita escalado horizontal ni despliegues sin interrupción.
- El tamaño inicial de 1 GB es una capacidad de arranque, no una previsión de crecimiento. Vigilar ocupación y planificar ampliación.
- Configurar y probar exportación/backup PER fuera del disco de servicio. No tratar snapshots automáticos del proveedor como única estrategia de backup.
- Tras el primer deploy, crear/añadir el dominio personalizado en Render, esperar el certificado TLS y probar `/health`, tienda, login de gestión y recuperación tras reinicio antes de introducir datos reales.

## 2. Cloudflare DNS y TLS

1. Añadir el dominio personalizado en Render.
2. En Cloudflare, crear el CNAME del subdominio elegido (por ejemplo `tienda`) apuntando al hostname `*.onrender.com` asignado al servicio.
3. Durante la verificación inicial, usar **DNS only**. Eliminar registros AAAA que entren en conflicto con el origen Render.
4. En Cloudflare SSL/TLS, usar **Full** según la guía de integración de Render.
5. Verificar el dominio en Render y esperar a que el certificado TLS figure activo.
6. Solo después, decidir si se activa el proxy Cloudflare (nube naranja). Si se activa, volver a probar login, carga de fotos y conexión SSE. Si aparecen errores de origen/certificado, volver temporalmente a DNS only y revisar la configuración de Render.

No configurar Workers ni reglas de reescritura de origen para el flujo normal: el frontend y la API se sirven desde el mismo proceso y mismo origen.

## 3. Reglas de caché y seguridad Cloudflare

- Bypass cache para `/api/*`, `/api/latati/*`, `/health` y `/api/latati/events`.
- No almacenar en caché respuestas de pedidos, perfiles, chats, intereses, fotos privadas ni respuestas de gestión.
- No transformar ni minificar las respuestas de `text/event-stream`; mantener el flujo SSE sin caché.
- No cachear HTML de tienda/gestión durante el rollout si se necesita invalidación inmediata. Los assets estáticos versionados podrán tener caché después de comprobar que sus nombres/URLs cambian con cada release.
- Mantener TLS entre cliente y Cloudflare y entre Cloudflare y Render.
- Activar protección WAF/rate limiting en rutas de login y creación de pedidos cuando el plan y las reglas disponibles lo permitan; mantener también límites y validaciones en el servidor Go. El WAF no sustituye autenticación ni autorización de PER.
- No publicar secretos en DNS, Workers, HTML, JavaScript o variables del cliente.

## 4. Verificación de despliegue

Después del deploy:
1. `GET https://<dominio>/health` devuelve HTTP 200.
2. La tienda y gestión se sirven desde el mismo dominio.
3. Login de gestión funciona con el PIN configurado en Render.
4. Crear producto, pedido, reservar stock, cancelar y comprobar devolución de stock.
5. Reiniciar/redeployar el servicio y verificar que el mismo RootCID recupera catálogo, pedidos y conversaciones.
6. Confirmar que el origen no permite CORS desde dominios no autorizados.
7. Mantener el servicio en modo de prueba hasta validar backup y restauración del directorio PER.

## Fuentes operativas

- Render Blueprint y discos: https://render.com/docs/blueprint-spec
- Render Persistent Disks: https://render.com/docs/disks
- Render + Cloudflare DNS: https://render.com/docs/configure-cloudflare-dns
- Render Custom Domains: https://render.com/docs/custom-domains

Este documento describe configuración objetivo. No significa que el servicio Render o la zona Cloudflare ya estén creados: eso requiere acceso explícito a las cuentas y verificación del dominio real.
