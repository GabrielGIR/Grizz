# Tarea 1: `GET /healthz`

Una ruta que responde «estoy viva». La usa quien opera el servidor para saber si la API levantó. No toca la base a propósito: si lo hiciera, cada consulta despertaría a Neon.

**Dónde**: `api/internal/plataforma/servidor/rutas.go`, donde dice `TODO(Gabriel)`. Son unas 5 líneas.

## Qué tiene que hacer

- `GET /healthz` responde `200` con el texto `ok`.
- Cualquier otro método, como `POST`, responde `405`.

## Pistas

1. `mux` decide qué función atiende cada ruta. Buscá su método `HandleFunc`.
2. Un handler es una función que recibe dos cosas: `w`, donde escribís la respuesta, y `r`, el pedido que llegó.
3. La ruta puede llevar el método adelante. Si lo ponés, el `405` sale solo.
4. Si no decís el estado, Go responde `200`.

## Qué leer

- [Routing Enhancements for Go 1.22](https://go.dev/blog/routing-enhancements), la primera parte.
- Los ejemplos de `HandleFunc` en [net/http](https://pkg.go.dev/net/http).

## Cómo comprobarlo

```bash
go test ./internal/plataforma/servidor -run Healthz
```

Ahora dice `estado = 404, se esperaba 200`. Cuando esté bien, dice `ok`.

Después miralo de verdad: `go run ./cmd/api` y abrí http://localhost:8080/healthz. No hace falta tener la base levantada. Se apaga con Ctrl+C.

## Errores comunes

| Qué ves | Qué pasa |
|---------|----------|
| `404` | La ruta no coincide: revisá la barra inicial y que haya **un solo** espacio entre el método y la ruta |
| `POST` da `200` | Falta el método en la ruta |
| `declared and not used` | Go no compila con variables sin usar. Si no usás un parámetro, llamalo `_` |

## Para pensar

Seguí un pedido desde `main.go` hasta tu handler. ¿Por cuántas funciones pasa? La respuesta está en la [guía del esqueleto](../esqueleto.md), sección 1.
