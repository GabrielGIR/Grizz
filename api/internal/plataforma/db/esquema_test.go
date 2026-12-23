package db_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Estos tests miran el esquema y no los datos: revisan solos cualquier tabla
// nueva, aunque nadie se acuerde de escribirle un test.

// anulacion son las únicas columnas de un documento que se pueden cambiar.
var anulacion = []string{"anulado_en", "anulado_por", "motivo_anulacion"}

// actualizables es la lista de ADR-0025: qué columnas puede cambiar app_api.
// Una tabla nueva tiene que sumarse acá.
var actualizables = map[string][]string{
	"usuarios":     {"email", "nombre"},
	"negocios":     {"baja_solicitada_en", "condicion_iva", "nombre", "plan_elegido", "plan_elegido_en", "sucursales_elegidas"},
	"membresias":   {"baja_en"},
	"sucursales":   {"archivado_en", "nombre"},
	"contadores":   {"ultimo"},
	"invitaciones": {"revocada_en", "usada_en", "usada_por"},

	"categorias":  {"archivado_en", "nombre"},
	"productos":   {"alicuota_iva", "archivado_en", "atributos", "categoria_id", "descripcion", "nombre"},
	"variantes":   {"archivado_en", "codigo_barras", "sku", "valores"},
	"precios":     {"precio"},
	"proveedores": {"archivado_en", "nombre"},

	"stock":                {"cantidad", "costo_promedio", "minimo"},
	"movimientos_stock":    {},
	"compras":              anulacion,
	"compra_lineas":        {},
	"ajustes":              {},
	"transferencias":       {},
	"transferencia_lineas": {},
	"importaciones":        {},

	"promociones":          {"activa", "archivado_en", "hasta"},
	"promocion_productos":  {},
	"promocion_categorias": {},
	"ventas":               anulacion,
	"venta_lineas":         {},
	"venta_pagos":          {},
	"devoluciones":         {},
	"devolucion_lineas":    {},

	"gasto_categorias": {"archivado_en", "nombre"},
	"gastos":           anulacion,

	"cotizaciones_dolar": {},
	"ipc_mensual":        {},
}

func tablas(t *testing.T, base *dbtest.Base) []string {
	t.Helper()
	return lista(t, base, `SELECT relname::text FROM pg_class
		WHERE relnamespace = 'public'::regnamespace AND relkind IN ('r', 'p')
		  AND relname <> 'goose_db_version' ORDER BY 1`)
}

// lista corre una consulta de una sola columna.
func lista(t *testing.T, base *dbtest.Base, sql string, args ...any) []string {
	t.Helper()
	filas, err := base.Admin.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	valores, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return valores
}

func TestTodaTablaTieneRLS(t *testing.T) {
	base := dbtest.Nueva(t)
	sinRLS := lista(t, base, `SELECT c.relname::text FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
		  AND c.relname <> 'goose_db_version'
		  AND (NOT (c.relrowsecurity AND c.relforcerowsecurity)
		       OR NOT EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid))`)
	for _, tabla := range sinRLS {
		t.Errorf("%s: falta ENABLE o FORCE ROW LEVEL SECURITY, o no tiene ninguna política", tabla)
	}
}

func TestLaAPISoloActualizaLasColumnasPermitidas(t *testing.T) {
	base := dbtest.Nueva(t)

	for _, permiso := range lista(t, base, `SELECT privilege_type || ' en ' || table_name
		FROM information_schema.table_privileges
		WHERE grantee IN ('app_api', 'PUBLIC') AND table_schema = 'public'
		  AND privilege_type IN ('UPDATE', 'DELETE', 'TRUNCATE')`) {
		t.Errorf("app_api tiene %s sobre la tabla entera", permiso)
	}

	for _, tabla := range tablas(t, base) {
		esperadas, ok := actualizables[tabla]
		if !ok {
			t.Errorf("%s no está en la lista de ADR-0025: agregala a actualizables", tabla)
			continue
		}
		columnas := lista(t, base, `SELECT column_name::text FROM information_schema.column_privileges
			WHERE grantee = 'app_api' AND table_schema = 'public'
			  AND privilege_type = 'UPDATE' AND table_name = $1 ORDER BY 1`, tabla)
		if !slices.Equal(columnas, esperadas) {
			t.Errorf("%s: app_api puede cambiar %v, se esperaba %v", tabla, columnas, esperadas)
		}
	}
}

// El plan lo activa solo grizz-admin: la API no puede ni al crear el negocio.
func TestLaAPINoPuedeCrearUnNegocioConPlan(t *testing.T) {
	base := dbtest.Nueva(t)
	columnas := lista(t, base, `SELECT column_name::text FROM information_schema.column_privileges
		WHERE grantee = 'app_api' AND privilege_type = 'INSERT' AND table_name = 'negocios' ORDER BY 1`)
	esperadas := []string{"condicion_iva", "creado_por", "id", "nombre", "prueba_hasta", "zona_horaria"}
	if !slices.Equal(columnas, esperadas) {
		t.Errorf("app_api puede insertar %v, se esperaba %v", columnas, esperadas)
	}
}

func TestLaAPINoPuedeSaltearRLS(t *testing.T) {
	base := dbtest.Nueva(t)
	peligrosos := lista(t, base, `SELECT m.rol || ' -> ' || r.rolname
		FROM pg_roles r, unnest(ARRAY['app_api', 'app_datos']) AS m (rol)
		WHERE (r.rolbypassrls OR r.rolsuper) AND pg_has_role(m.rol, r.oid, 'MEMBER')`)
	for _, p := range peligrosos {
		t.Errorf("puede saltear RLS: %s", p)
	}
}

// Una clave foránea entre tablas de un negocio tiene que incluir negocio_id: las
// claves foráneas no pasan por RLS, y con el UUID solo se podría apuntar a una
// fila de otro negocio.
func TestLasClavesForaneasIncluyenElNegocio(t *testing.T) {
	base := dbtest.Nueva(t)
	sueltas := lista(t, base, `
		SELECT f.conrelid::regclass::text || ': ' || pg_get_constraintdef(f.oid)
		FROM pg_constraint f
		WHERE f.contype = 'f' AND f.connamespace = 'public'::regnamespace
		  AND EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid = f.confrelid AND a.attname = 'negocio_id')
		  AND NOT EXISTS (SELECT FROM pg_attribute a
		                  WHERE a.attrelid = f.conrelid AND a.attname = 'negocio_id' AND a.attnum = ANY (f.conkey))`)
	for _, clave := range sueltas {
		t.Errorf("a esta clave foránea le falta negocio_id: %s", clave)
	}
}
