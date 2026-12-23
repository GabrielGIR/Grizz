# Tarea 4: el negocio A no ve las sucursales de B

Esta vez el test lo escribís vos. Es el más importante de Grizz: comprueba que un cliente no vea los datos de otro.

**Dónde**: un archivo nuevo, `api/internal/plataforma/db/sucursales_test.go`, con `package db_test` arriba.

**Tu modelo**: `TestAislamientoDeNegociosYMembresias`, en `db_test.go`. Leelo antes de empezar.

## Qué tiene que comprobar

Con una sucursal en A y otra en B, y **parado en el negocio A**:

1. Un `SELECT count(*)` da 1, no 2.
2. Un `UPDATE` sobre la sucursal de B cambia 0 filas.
3. Un `INSERT` con el `negocio_id` de B da error.

## Pistas

1. Una función es un test si se llama `Test...` y recibe `t *testing.T`.
2. Todo test tiene tres partes: preparar, hacer, comprobar.
3. Para **preparar**, lo que ya existe:
   - `base := dbtest.Nueva(t)` y `bd := abrir(t, base)`
   - `a := base.CrearNegocio(t)`: trae `a.ID`, `a.DuenoID` y `a.Dueno`
   - `base.Ejecutar(t, sql, args...)`: corre SQL salteando RLS, para insertar las dos sucursales
   - `dbtest.NuevoID(t)`: un ID nuevo
4. Para **pararte en A**, `bd.EnNegocio(...)`. Las consultas van adentro de la función, con `tx`. Si usaras `base.Admin`, el test no probaría nada: ese rol ve todo.
5. `tx.QueryRow(...).Scan(&filas)` lee un valor. `tx.Exec(...)` devuelve cuántas filas cambió, con `RowsAffected()`.
6. Poné el `INSERT` prohibido **al final**: después de un error, Postgres no acepta nada más en esa transacción.
7. Para comprobar ese error, `esperarCodigo(t, err, sinPermiso)`.
8. `t.Errorf` marca la falla y sigue. `t.Fatal` corta ahí: usalo cuando seguir no tiene sentido.

## Qué leer

- [Add a test](https://go.dev/doc/tutorial/add-a-test), del tutorial oficial.
- [Go by Example: Testing](https://gobyexample.com/testing).

## Cómo comprobarlo

```bash
go test ./internal/plataforma/db -run Sucursales
```

Que pase no alcanza: puede pasar porque está mal hecho. **Hacelo fallar.** En tu migración, cambiá la política por una que deje pasar todo:

```sql
USING (true) WITH CHECK (true)
```

Corré el test: tienen que fallar **las tres** comprobaciones. Si alguna sigue pasando, no está probando lo que creés. Después dejá la política como estaba.

No sirve con borrar la política: sin ninguna, Postgres esconde todo, y las comprobaciones 2 y 3 seguirían pasando.
