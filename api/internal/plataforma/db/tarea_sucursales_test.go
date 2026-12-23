package db_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Tarea de Gabriel, punto 3: falla hasta que exista la migración de sucursales.
// Instrucciones en docs/guias/tareas/03-migracion-sucursales.md.
//
// Que tenga RLS y los permisos justos lo revisan solos los tests de esquema_test.go.
func TestTarea3Sucursales(t *testing.T) {
	base := dbtest.Nueva(t)
	if !slices.Contains(tablas(t, base), "sucursales") {
		t.Fatal("no existe la tabla sucursales: falta api/migraciones/0004_sucursales.sql")
	}
	a, b := base.CrearNegocio(t), base.CrearNegocio(t)
	bd := abrir(t, base)

	// enA corre una sentencia como la API, desde el negocio A.
	enA := func(sql string, args ...any) error {
		return bd.EnNegocio(t.Context(), a.Dueno, a.ID, func(tx pgx.Tx, _ db.Membresia) error {
			_, err := tx.Exec(t.Context(), sql, args...)
			return err
		})
	}
	const crear = `INSERT INTO sucursales (id, negocio_id, nombre, creado_por) VALUES ($1, $2, $3, $4)`

	deA, deB := dbtest.NuevoID(t), dbtest.NuevoID(t)
	base.Ejecutar(t, crear, deB, b.ID, "Centro", b.DuenoID)

	if err := enA(crear, deA, a.ID, "Centro", a.DuenoID); err != nil {
		t.Fatalf("la API no puede crear una sucursal en su negocio (¿faltan los GRANT o la política?): %v", err)
	}
	if err := enA(`UPDATE sucursales SET nombre = 'Norte', archivado_en = now() WHERE id = $1`, deA); err != nil {
		t.Errorf("la API no puede renombrar ni archivar: %v", err)
	}
	if err := enA(crear, dbtest.NuevoID(t), a.ID, "  ", a.DuenoID); err == nil {
		t.Error("deja crear una sucursal con el nombre en blanco: falta un CHECK")
	}

	// La clave foránea que quedó pendiente en 0003_membresias.sql.
	const sumar = `INSERT INTO membresias (id, negocio_id, usuario_id, rol, sucursal_id, creado_por)
		VALUES ($1, $2, $3, 'empleado', $4, $5)`
	empleado, _ := base.CrearUsuario(t)
	esperarCodigo(t, enA(sumar, dbtest.NuevoID(t), a.ID, empleado, deB, a.DuenoID), claveForanea)
	if err := enA(sumar, dbtest.NuevoID(t), a.ID, empleado, deA, a.DuenoID); err != nil {
		t.Errorf("no deja sumar un empleado a una sucursal propia: %v", err)
	}

	// La purga borra el negocio y todo lo suyo tiene que irse con él.
	if _, err := base.Admin.Exec(t.Context(), `DELETE FROM negocios WHERE id = $1`, a.ID); err != nil {
		t.Errorf("no se puede borrar un negocio con sucursales (¿falta ON DELETE CASCADE?): %v", err)
	}
}

const claveForanea = "23503"
