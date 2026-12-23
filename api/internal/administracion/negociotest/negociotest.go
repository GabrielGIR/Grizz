// Package negociotest llena un negocio con datos en todas sus tablas, para
// probar lo que las recorre todas: la exportación y la purga.
package negociotest

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Datos son los IDs que hacen falta para seguir preparando un caso.
type Datos struct {
	SucursalID uuid.UUID
	EmpleadoID uuid.UUID
	Producto   dbtest.Producto
	VentaID    uuid.UUID
}

// Llenar le crea al menos una fila en cada tabla con negocio_id. Falla si queda
// alguna vacía: quien suma una tabla nueva la tiene que agregar acá, y así la
// purga y la exportación se prueban también con ella.
func Llenar(t *testing.T, base *dbtest.Base, n dbtest.Negocio) Datos {
	t.Helper()
	d := Datos{SucursalID: n.CrearSucursal(t, "Centro"), VentaID: dbtest.NuevoID(t)}
	norte := n.CrearSucursal(t, "Norte")
	d.EmpleadoID, _ = n.CrearMiembro(t, "empleado", d.SucursalID)
	d.Producto = n.CrearProducto(t, "Casco integral", "M")
	variante := d.Producto.Variantes[0]
	n.PonerPrecio(t, d.SucursalID, variante, "1500")
	n.CargarStock(t, d.SucursalID, variante, "10", "900.5")

	invitacion := dbtest.NuevoID(t)
	base.Ejecutar(t, `INSERT INTO invitaciones (id, negocio_id, token_hash, rol, sucursal_id, vence_en, usada_en, usada_por, creado_por)
		VALUES ($1, $2, $3, 'empleado', $4, now(), now(), $5, $6)`,
		invitacion, n.ID, invitacion[:], d.SucursalID, d.EmpleadoID, n.DuenoID)

	proveedor, compra := dbtest.NuevoID(t), dbtest.NuevoID(t)
	base.Ejecutar(t, `INSERT INTO proveedores (id, negocio_id, nombre, creado_por) VALUES ($1, $2, 'Mayorista', $3)`,
		proveedor, n.ID, n.DuenoID)
	base.Ejecutar(t, `INSERT INTO compras (id, negocio_id, sucursal_id, numero, proveedor_id, total, hash_pedido, creado_por)
		VALUES ($1, $2, $3, 1, $4, 9005, '\x01', $5)`, compra, n.ID, d.SucursalID, proveedor, n.DuenoID)
	base.Ejecutar(t, `INSERT INTO compra_lineas (id, negocio_id, compra_id, variante_id, cantidad, costo_unitario)
		VALUES ($1, $2, $3, $4, 10, 900.5)`, dbtest.NuevoID(t), n.ID, compra, variante)
	base.Ejecutar(t, `INSERT INTO ajustes (id, negocio_id, sucursal_id, variante_id, cantidad, costo_unitario, motivo, hash_pedido, creado_por)
		VALUES ($1, $2, $3, $4, -2, 900.5, 'rotura', '\x01', $5)`, dbtest.NuevoID(t), n.ID, d.SucursalID, variante, n.DuenoID)
	transferencia := dbtest.NuevoID(t)
	base.Ejecutar(t, `INSERT INTO transferencias (id, negocio_id, origen_id, destino_id, hash_pedido, creado_por)
		VALUES ($1, $2, $3, $4, '\x01', $5)`, transferencia, n.ID, d.SucursalID, norte, n.DuenoID)
	base.Ejecutar(t, `INSERT INTO transferencia_lineas (id, negocio_id, transferencia_id, variante_id, cantidad, costo_unitario)
		VALUES ($1, $2, $3, $4, 1, 900.5)`, dbtest.NuevoID(t), n.ID, transferencia, variante)
	base.Ejecutar(t, `INSERT INTO importaciones (id, negocio_id, sucursal_id, filas, hash_pedido, creado_por)
		VALUES ($1, $2, $3, 1, '\x01', $4)`, dbtest.NuevoID(t), n.ID, d.SucursalID, n.DuenoID)

	promocion := dbtest.NuevoID(t)
	base.Ejecutar(t, `INSERT INTO promociones (id, negocio_id, nombre, tipo, porcentaje, desde, hasta, creado_por)
		VALUES ($1, $2, 'Liquidación', 'porcentaje', 10, '2026-01-01', '2026-12-31', $3)`, promocion, n.ID, n.DuenoID)
	base.Ejecutar(t, `INSERT INTO promocion_productos (negocio_id, promocion_id, producto_id) VALUES ($1, $2, $3)`,
		n.ID, promocion, d.Producto.ID)
	base.Ejecutar(t, `INSERT INTO promocion_categorias (negocio_id, promocion_id, categoria_id) VALUES ($1, $2, $3)`,
		n.ID, promocion, d.Producto.CategoriaID)

	// La vende el empleado, a las 23:30 del 31 de octubre en Argentina: en UTC ya
	// es noviembre.
	linea, devolucion := dbtest.NuevoID(t), dbtest.NuevoID(t)
	base.Ejecutar(t, `INSERT INTO ventas (id, negocio_id, sucursal_id, numero, subtotal, descuento_medio_pago, total, hash_pedido, creado_por, creado_en)
		VALUES ($1, $2, $3, 1, 2700, 0, 2700, '\x01', $4, '2026-11-01T02:30:00Z')`, d.VentaID, n.ID, d.SucursalID, d.EmpleadoID)
	base.Ejecutar(t, `INSERT INTO venta_lineas (id, negocio_id, venta_id, orden, variante_id, producto_id, categoria_id, descripcion,
			cantidad, precio_lista, precio_cobrado, promocion_id, importe, total, alicuota_iva, costo_unitario)
		VALUES ($1, $2, $3, 1, $4, $5, $6, 'Casco integral · M', 2, 1500, 1350, $7, 2700, 2700, 0, 900.5)`,
		linea, n.ID, d.VentaID, variante, d.Producto.ID, d.Producto.CategoriaID, promocion)
	base.Ejecutar(t, `INSERT INTO venta_pagos (negocio_id, venta_id, medio, monto) VALUES ($1, $2, 'efectivo', 2700)`, n.ID, d.VentaID)
	base.Ejecutar(t, `INSERT INTO devoluciones (id, negocio_id, sucursal_id, venta_id, numero, medio_reintegro, total, hash_pedido, creado_por)
		VALUES ($1, $2, $3, $4, 1, 'efectivo', 1350, '\x01', $5)`, devolucion, n.ID, d.SucursalID, d.VentaID, n.DuenoID)
	base.Ejecutar(t, `INSERT INTO devolucion_lineas (id, negocio_id, devolucion_id, venta_linea_id, cantidad, monto)
		VALUES ($1, $2, $3, $4, 1, 1350)`, dbtest.NuevoID(t), n.ID, devolucion, linea)

	categoria := dbtest.NuevoID(t)
	base.Ejecutar(t, `INSERT INTO gasto_categorias (id, negocio_id, nombre, creado_por) VALUES ($1, $2, 'Alquiler', $3)`,
		categoria, n.ID, n.DuenoID)
	base.Ejecutar(t, `INSERT INTO gastos (id, negocio_id, categoria_id, fecha, monto, hash_pedido, creado_por, anulado_por, anulado_en, motivo_anulacion)
		VALUES ($1, $2, $3, '2026-10-31', 500, '\x01', $4, $4, now(), 'Estaba repetido')`, dbtest.NuevoID(t), n.ID, categoria, n.DuenoID)

	for tabla, filas := range Contar(t, base, n.ID) {
		if filas == 0 {
			t.Fatalf("la tabla %s no tiene datos de prueba: sumala a negociotest.Llenar", tabla)
		}
	}
	return d
}

// Tablas son todas las que tienen negocio_id, según la base.
func Tablas(t *testing.T, base *dbtest.Base) []string {
	t.Helper()
	filas, err := base.Admin.Query(t.Context(), `SELECT table_name::text FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name = 'negocio_id' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	tablas, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return tablas
}

// Contar dice cuántas filas tiene el negocio en cada tabla.
func Contar(t *testing.T, base *dbtest.Base, negocioID uuid.UUID) map[string]int {
	t.Helper()
	cuantas := map[string]int{}
	for _, tabla := range Tablas(t, base) {
		var filas int
		sql := `SELECT count(*) FROM ` + pgx.Identifier{tabla}.Sanitize() + ` WHERE negocio_id = $1`
		if err := base.Admin.QueryRow(t.Context(), sql, negocioID).Scan(&filas); err != nil {
			t.Fatalf("contar %s: %v", tabla, err)
		}
		cuantas[tabla] = filas
	}
	return cuantas
}
