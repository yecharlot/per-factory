# Cómo crear un vertical en minutos

1. Copia `specs/inventario.yaml` → `specs/mi-app.yaml`
2. Edita `app.name`, roles, entities, transitions, invariants
3. `python3 generator/generate.py specs/mi-app.yaml -o output/mi-app`
4. `cd output/mi-app && go run ./cmd/server`
5. Prueba con curl o abre `/app/`
6. Despliega la carpeta en Render con el `render.yaml` generado

## Diseño minucioso (lo único manual de verdad)

- Qué entidades existen
- Qué capacidades tiene cada rol
- Qué transiciones son legales
- Qué invariantes nunca pueden romperse

El generador enlaza el resto.

## Studio visual (sin editar YAML a mano)

```bash
# desde la raíz del repo per-factory
go run ./cmd/studio
# abre http://127.0.0.1:7171
```

1. Elige plantilla (ValesPlus, La Tati, NEXO, Inventario, Landing)
2. Ajusta entidades, roles y transiciones en el panel
3. **Generar app** → escribe en `output/<nombre>`
4. `cd output/<nombre> && go run ./cmd/server`

## Verticales incluidos como presets

| Preset | Origen inspiración | Entidades |
|--------|--------------------|-----------|
| inventario | smart-wms / WMS | InventoryItem |
| valesplus | ValesPlus / PrismaTec | Vale |
| latati-catalog | Latati / Gestion-Latati | Product, Order |
| nexo-home | NexoWork | Job |
| landing-saas | marketing | (frontend only) |
