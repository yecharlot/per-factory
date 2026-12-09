# La Tati · vertical real sobre lógica PER

UI tomada del vertical original **Latati** (misma experiencia de catálogo/pedido/chat).
Backend propio con:

- persistencia durable (`data/latati-per.json`)
- control de stock al crear pedido
- transiciones de estado de orden acotadas
- API compatible: `/api/latati/*`

```bash
go run ./cmd/server
# abre http://localhost:8080/
```
