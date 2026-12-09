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
