---
status: aceptada, modificada por ADR-0024, ADR-0026, ADR-0028 y ADR-0031
date: 2026-12-14
---

# Convenciones de la API: validación, decimales, idempotencia y paginación

Modifica [ADR-0006](0006-contrato-openapi.md) y la consecuencia de validación de [ADR-0002](0002-go-net-http.md).

## Contexto y planteo del problema

ADR-0002 y ADR-0006 asumen que `oapi-codegen` valida la entrada. **No es así**: el servidor generado (incluido `strict-server`) decodifica el JSON en structs, pero no comprueba obligatorios, formatos, `minimum` ni `pattern`. Además:

- Un `type: number` sin formato se genera como `float32` en Go y `number` en TypeScript: plata con errores binarios.
- Un reintento (red móvil, arranque en frío que supera el timeout del cliente) registra la venta dos veces.
- No hay reglas de versión, paginación ni zona horaria.

## Factores de decisión

- La entrada se valida en el borde, una sola vez, a partir del contrato.
- Plata y cantidades exactas de punta a punta.
- Reintentar es seguro.
- Lo mínimo para que la app nativa futura no rompa.

## Opciones consideradas

**Validación**: (1) middleware `oapi-codegen/nethttp-middleware` con el mismo `openapi.yaml`; (2) validar a mano en cada handler.
**Decimales**: (1) `string` con patrón; (2) entero en centavos; (3) `number`.
**Idempotencia**: (1) el cliente genera el UUID del recurso; (2) header `Idempotency-Key` con tabla de respuestas guardadas.

## Decisión

**Validación**

- `nethttp-middleware.OapiRequestValidatorWithOptions` delante de los handlers generados, con el spec embebido (`//go:embed openapi.yaml`). Sus errores se devuelven como `application/problem+json` con estado `400`/`422`.
- `http.MaxBytesReader` de **1 MB** por request (la importación CSV tiene su propio límite, abajo). Lambda rechaza igual todo lo que supere 6 MB.

**Decimales**: los montos, costos y cantidades son `string` en el contrato.

```yaml
Monto:
  type: string
  pattern: '^-?\d{1,12}(\.\d{1,2})?$'
  x-go-type: decimal.Decimal
  x-go-type-import: { path: github.com/shopspring/decimal }
```

Con patrones equivalentes para `Costo` (4 decimales) y `Cantidad` (3). El front muestra los strings tal cual; los totales los calcula siempre el servidor. Se descarta "centavos en enteros" porque las cantidades y los costos tienen 3 y 4 decimales.

**Idempotencia**: toda operación que **crea** un documento (venta, compra, gasto, transferencia, ajuste, importación) recibe el `id` (UUID v7) generado por el cliente.

- `INSERT ... ON CONFLICT (id) DO NOTHING`. Si no insertó y la fila es visible (mismo negocio), se responde `200` con el documento existente. Si no es visible, `409`.
- Anular es un `UPDATE ... WHERE anulado_en IS NULL`: repetirlo responde con el documento ya anulado.
- Se descarta `Idempotency-Key`: exige otra tabla y guardar respuestas.

**Rutas y versión**: prefijo `/v1`. Un cambio incompatible crea `/v2`; mientras tanto solo se agregan campos opcionales.

**Paginación**: por cursor sobre el `id` (los UUID v7 están ordenados por tiempo): `?limite=50&despues=<id>`, respuesta con `siguiente` (null al final). Límite máximo 200. Sin `OFFSET`.

**Fechas y zona horaria**

- La API intercambia instantes en RFC 3339 con zona (`timestamptz` en la base).
- `negocios.zona_horaria` (default `America/Argentina/Buenos_Aires`). Los cortes de día y de mes del dashboard y el vencimiento de la prueba se calculan en esa zona: `date_trunc('month', creado_en AT TIME ZONE $zona)`.

**Importación CSV**: hasta 2 MB y 5.000 filas por archivo, procesadas en la misma request (entra en 30 s). Archivos más grandes se rechazan con un mensaje que pide dividirlos. Pasar a proceso asincrónico solo si los clientes lo piden.

### Consecuencias

- 👍 Lo que declara el contrato se cumple, sin código de validación a mano.
- 👍 Sin errores de redondeo en ningún cliente.
- 👍 El cliente puede reintentar cualquier alta sin duplicar.
- 👎 El front no puede sumar montos con `+`: debe pedir los totales al servidor o usar una librería decimal.
- 👎 El límite de CSV puede no alcanzar para un catálogo grande.
