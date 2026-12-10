# PER Factory — contrato de integración del runtime

## Versión de dependencia

Factory fija el módulo:

- Módulo: `github.com/yecharlot/PrismaTec-PER`
- Paquete: `github.com/yecharlot/PrismaTec-PER/runtime`
- Commit: `98c87fb3b3471c17b333c690671ea9816d49d051`
- Pseudo-versión Go: `v0.0.0-20261209122716-98c87fb3b347`
- Toolchain mínima: Go 1.26

No usar `@latest`, `main` ni una copia local del runtime como sustituto de esta dependencia.

## Frontera implementada

`internal/perruntime` es un adaptador del host, no una reimplementación de PER.

1. `Open(path)` abre `per.OpenIPFSStore`.
2. `OpenEntity` construye `per.Config` con identidad, autoridad, autenticador, persister, outbox e invariantes explícitos.
3. `per.RecoverEntity` reconstruye estado e historial desde el almacén content-addressed.
4. `Propose` reenvía la propuesta a `Entity.RequestTransition`.
5. PER autentica al actor, comprueba capacidad y versión, aplica la operación a un draft aislado, valida invariantes y confirma registro + outbox atómicamente.

La capa HTTP no debe llamar directamente a `MutableState`, modificar snapshots ni escribir registros por fuera de `RequestTransition`.

## Identidad y autoridad

- RootCID identifica la continuidad del organismo; debe ser estable y no derivarse del proceso ni del host.
- NodeID representa la custodia actual.
- PeerID representa transporte.
- El autenticador del adaptador solo acepta actor IDs que el host ya haya autenticado. No transforma un rol, un bearer arbitrario o un campo del JSON en identidad válida.
- La autoridad PER decide capacidades. Autenticación e autorización son controles distintos.

En la aplicación real, el host debe sustituir la lista estática de actores del adaptador por su proveedor autenticador validado (sesión, firma o identidad de servicio). No aceptar credenciales suministradas por el cliente como actor ID.

## Persistencia y recuperación

`IPFSStore` es un datastore Pebble local que persiste bloques CIDv1 y manifiestos de commit. El runtime implementa el outbox durable y recuperación de historia. Un proceso debe ser propietario exclusivo de una ruta Pebble; no abrir la misma ruta desde dos procesos.

La capa de Factory no debe añadir JSON/SQLite como fuente autoritativa paralela. Los datos de negocio existentes deben migrarse mediante importación validada a organismos PER, conservando identificadores y procedencia. La migración debe ser idempotente y verificable antes de retirar el formato anterior.

## Lo que no se considera terminado

- Completar la migración de La Tati: su agregado actual ya persiste productos, stock, pedidos y chat por transiciones PER; faltan los contratos de gestión, perfiles, fotos, eventos, intereses y autenticación.
- Importar y preservar las aplicaciones fuente originales, sus contratos de API, UI, integraciones y reglas de negocio.
- Reemplazar la autenticación de demostración y CORS abierto por controles de producción.
- Implementar configuración de custodia, claves y privacidad según el entorno.
- Conectar el outbox a los adaptadores de replicación requeridos por cada despliegue.
- Pruebas de aceptación funcionales y de recuperación con datos de cada vertical.
- Build reproducible, pruebas de carrera, análisis estático y validación del despliegue.

## Secuencia de migración

1. **Runtime foundation**: dependencia fijada, adaptador, pruebas de commit/recuperación/autenticación. (Base añadida; requiere ejecutar pruebas con Go 1.26.)
2. **La Tati**: usar inicialmente un organismo agregado de tienda para que reserva de stock + creación de pedido sean una sola transición atómica; mantener RootCID estable. Separar Product/Order/Conversation solo cuando exista una semántica transaccional cross-entity adecuada. Preservar ambas UIs y completar la paridad de rutas/payloads con el backend fuente.
3. **Factory generator**: generar adaptadores PER reales y manifests de despliegue, nunca stores simulados; hacer generación no destructiva mediante staging y validación.
4. **Source catalog**: importar repositorios originales con commit/ref fijado, detectar sus stacks y preservar su árbol; no regenerar su interfaz desde YAML.
5. **Hardening**: autenticación, autorización, CORS, secretos, privacidad, observabilidad, recuperación y pruebas end-to-end.
6. **Release**: solo marcar una vertical como desplegable tras ejecutar y registrar toda la matriz de pruebas.

## Regla de aceptación

Una vertical solo puede etiquetarse como `PER-backed` cuando todas sus mutaciones persistentes de negocio atraviesan `RequestTransition`, se recuperan desde RootCID, preservan su comportamiento fuente y superan pruebas funcionales, de autorización, de reinicio y de concurrencia. La presencia de la dependencia en `go.mod` por sí sola no satisface este criterio.
