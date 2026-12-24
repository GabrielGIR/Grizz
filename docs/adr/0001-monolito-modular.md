---
status: aceptada, modificada por ADR-0033
date: 2026-12-14
---

# Monolito modular: núcleo común + módulos por rubro

## Contexto y planteo del problema

La plataforma arranca con una plantilla de **compra-venta**, pero tiene que crecer hacia **restaurantes** (recetas que consumen insumos, mesas) y **peluquerías** (servicios, turnos, agenda, comprobante). Estos rubros venden cosas de naturaleza distinta: variantes con stock, platos sin stock propio, servicios con tiempo. El proyecto lo desarrolla una sola persona.

¿Cómo se organiza el sistema para que sumar un rubro no obligue a rehacer lo existente?

## Factores de decisión

- Un solo desarrollador: el costo operativo de cada pieza desplegable cuenta.
- Sumar un rubro tiene que ser *agregar* código y tablas, no modificar las existentes.
- Un negocio puede combinar rubros (cafetería que también vende café en grano).
- Consistencia transaccional: una venta toca ventas, stock y caja en una sola transacción.

## Opciones consideradas

1. **Monolito modular**: un binario, paquetes con límites explícitos.
2. **Microservicios** por rubro o por dominio.
3. **Modelo genérico** (tablas EAV o columnas JSON para "atributos del rubro").
4. **Un producto separado por rubro** (forks de la plantilla).

## Decisión

Opción 1. Un único servicio Go dividido en:

- **Núcleo** (`internal/nucleo/...`): negocios, sucursales, usuarios y membresías, clientes, proveedores, ventas y medios de pago, gastos, dashboard, planes.
- **Módulos por rubro** (`internal/modulos/<nombre>`): `inventario` (MVP), luego `recetas`, `servicios`.

Reglas de dependencia:

- Un módulo depende solo del núcleo, **nunca** de otro módulo.
- El núcleo no importa módulos: los módulos se registran (rutas, hooks de venta) al arrancar.
- Cada módulo es dueño de sus tablas; otro módulo no las consulta directamente.

Una **plantilla** es un conjunto predefinido de módulos activados por negocio (`negocio_modulos`). Compra-venta = `inventario`. Restaurante = `recetas` (+ `inventario` para insumos). Peluquería = `servicios`.

Extensión de líneas de venta: en el MVP `venta_lineas.variante_id NOT NULL`. Cuando llegue `servicios`, una migración aditiva vuelve `variante_id` nullable, agrega `servicio_id` y un `CHECK (num_nonnulls(variante_id, servicio_id) = 1)`.

### Consecuencias

- 👍 Un solo deploy, una sola base, transacciones ACID entre dominios.
- 👍 Los límites entre paquetes permiten extraer un módulo a servicio aparte en el futuro si hiciera falta.
- 👍 Combinar rubros es configuración, no código.
- 👎 Go no impone los límites entre paquetes por sí solo: hay que vigilarlos (revisión, o un linter de dependencias como `depguard`/`go-arch-lint`).
- 👎 Todo escala junto; aceptable para el volumen esperado.

## Más información

- Martin Fowler, [MonolithFirst](https://martinfowler.com/bliki/MonolithFirst.html)
- Kamil Grzybek, [Modular Monolith: A Primer](https://www.kamilgrzybek.com/blog/posts/modular-monolith-primer)
- Go, [Organizing a Go module](https://go.dev/doc/modules/layout) (uso de `internal/`)
