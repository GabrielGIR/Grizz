package inventario_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

func TestCategorias(t *testing.T) {
	c := nuevoCatalogo(t)
	crear := func(quien auth.Identidad, nombre string) error {
		_, err := c.m.CrearCategoria(c.como(t, quien), contrato.CrearCategoriaRequestObject{
			Params: contrato.CrearCategoriaParams{XNegocioId: c.ID}, Body: &contrato.EtiquetaNueva{Nombre: nombre},
		})
		return err
	}
	cambiar := func(quien auth.Identidad, id uuid.UUID, b contrato.EtiquetaCambios) (contrato.CambiarCategoriaResponseObject, error) {
		return c.m.CambiarCategoria(c.como(t, quien), contrato.CambiarCategoriaRequestObject{
			Id: id, Params: contrato.CambiarCategoriaParams{XNegocioId: c.ID}, Body: &b,
		})
	}
	listar := func(quien auth.Identidad, archivadas bool) string {
		r, err := c.m.ListarCategorias(c.como(t, quien), contrato.ListarCategoriasRequestObject{
			Params: contrato.ListarCategoriasParams{XNegocioId: c.ID, Archivadas: &archivadas},
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.(contrato.ListarCategorias200JSONResponse) == nil {
			t.Error("la lista es nil: saldría null")
		}
		nombres := ""
		for _, e := range r.(contrato.ListarCategorias200JSONResponse) {
			nombres += e.Nombre + ","
		}
		return nombres
	}

	if nombres := listar(c.empleado, false); nombres != "" {
		t.Errorf("sin categorías: %q", nombres)
	}
	cascos := c.crearCategoria(t, "  Cascos ")
	c.espera(t, crear(c.encargado, "Aceites"), "")
	c.espera(t, crear(c.empleado, "Bujías"), "rol_no_permitido")
	c.espera(t, crear(c.Dueno, "CASCOS"), "categoria_repetida")
	if nombres := listar(c.empleado, false); nombres != "Aceites,Cascos," {
		t.Errorf("listado: %q", nombres)
	}

	nuevo, si, no := " Cascos y guantes ", true, false
	r, err := cambiar(c.encargado, cascos, contrato.EtiquetaCambios{Nombre: &nuevo})
	if err != nil || r.(contrato.CambiarCategoria200JSONResponse).Nombre != "Cascos y guantes" {
		t.Errorf("renombrar: %v, %v", r, err)
	}
	aceites := "aceites"
	_, err = cambiar(c.Dueno, cascos, contrato.EtiquetaCambios{Nombre: &aceites})
	c.espera(t, err, "categoria_repetida")
	_, err = cambiar(c.empleado, cascos, contrato.EtiquetaCambios{Nombre: &nuevo})
	c.espera(t, err, "rol_no_permitido")
	_, err = cambiar(c.Dueno, uuid.New(), contrato.EtiquetaCambios{Nombre: &nuevo})
	c.espera(t, err, "no_existe")
	ajena := nuevoCatalogo(t).crearCategoria(t, "De otro negocio")
	_, err = cambiar(c.Dueno, ajena, contrato.EtiquetaCambios{Nombre: &nuevo})
	c.espera(t, err, "no_existe")

	// Con un producto adentro no se archiva; con el producto archivado, sí.
	producto, err := c.crearProducto(t, c.Dueno, unProducto(cascos, "Casco"))
	c.espera(t, err, "")
	_, err = cambiar(c.Dueno, cascos, contrato.EtiquetaCambios{Archivada: &si})
	c.espera(t, err, "categoria_con_productos")
	if archivada := c.base.Valor(t, `SELECT archivado_en FROM categorias WHERE id = $1`, cascos); archivada != "" {
		t.Error("quedó archivada con productos")
	}
	_, err = c.cambiarProducto(t, c.Dueno, producto.Id, contrato.ProductoCambios{Archivado: &si})
	c.espera(t, err, "")
	r, err = cambiar(c.Dueno, cascos, contrato.EtiquetaCambios{Archivada: &si})
	if err != nil || !r.(contrato.CambiarCategoria200JSONResponse).Archivada {
		t.Errorf("archivar: %v, %v", r, err)
	}
	if nombres := listar(c.Dueno, false); nombres != "Aceites," {
		t.Errorf("sin las archivadas: %q", nombres)
	}
	if nombres := listar(c.Dueno, true); nombres != "Aceites,Cascos y guantes," {
		t.Errorf("con las archivadas: %q", nombres)
	}
	// A una archivada no se le suman productos, ni vuelven los que tenía.
	_, err = c.crearProducto(t, c.Dueno, unProducto(cascos, "Otro casco"))
	c.espera(t, err, "categoria_archivada")
	_, err = c.cambiarProducto(t, c.Dueno, producto.Id, contrato.ProductoCambios{Archivado: &no})
	c.espera(t, err, "categoria_archivada")
	_, err = cambiar(c.Dueno, cascos, contrato.EtiquetaCambios{Archivada: &no})
	c.espera(t, err, "")

	c.Vencer(t, 1)
	c.espera(t, crear(c.Dueno, "Tarde"), "solo_lectura")
}

func TestProveedores(t *testing.T) {
	c := nuevoCatalogo(t)
	crear := func(quien auth.Identidad, nombre string) (uuid.UUID, error) {
		r, err := c.m.CrearProveedor(c.como(t, quien), contrato.CrearProveedorRequestObject{
			Params: contrato.CrearProveedorParams{XNegocioId: c.ID}, Body: &contrato.EtiquetaNueva{Nombre: nombre},
		})
		if err != nil {
			return uuid.Nil, err
		}
		return r.(contrato.CrearProveedor201JSONResponse).Id, nil
	}
	cambiar := func(quien auth.Identidad, id uuid.UUID, b contrato.EtiquetaCambios) error {
		_, err := c.m.CambiarProveedor(c.como(t, quien), contrato.CambiarProveedorRequestObject{
			Id: id, Params: contrato.CambiarProveedorParams{XNegocioId: c.ID}, Body: &b,
		})
		return err
	}
	listar := func(quien auth.Identidad, archivados bool) (contrato.ListarProveedores200JSONResponse, error) {
		r, err := c.m.ListarProveedores(c.como(t, quien), contrato.ListarProveedoresRequestObject{
			Params: contrato.ListarProveedoresParams{XNegocioId: c.ID, Archivadas: &archivados},
		})
		if err != nil {
			return nil, err
		}
		return r.(contrato.ListarProveedores200JSONResponse), nil
	}

	id, err := crear(c.encargado, " Motopartes SA ")
	c.espera(t, err, "")
	_, err = crear(c.Dueno, "motopartes sa")
	c.espera(t, err, "proveedor_repetido")
	_, err = crear(c.empleado, "Otro")
	c.espera(t, err, "rol_no_permitido")
	_, err = listar(c.empleado, false)
	c.espera(t, err, "rol_no_permitido")
	if lista, err := listar(c.encargado, false); err != nil || len(lista) != 1 || lista[0].Nombre != "Motopartes SA" {
		t.Errorf("listado: %v, %v", lista, err)
	}

	si, nombre := true, "Motopartes SRL"
	c.espera(t, cambiar(c.empleado, id, contrato.EtiquetaCambios{Nombre: &nombre}), "rol_no_permitido")
	c.espera(t, cambiar(c.Dueno, uuid.New(), contrato.EtiquetaCambios{Nombre: &nombre}), "no_existe")
	c.espera(t, cambiar(c.encargado, id, contrato.EtiquetaCambios{Nombre: &nombre, Archivada: &si}), "")
	if lista, err := listar(c.Dueno, false); err != nil || lista == nil || len(lista) != 0 {
		t.Errorf("sin los archivados: %v, %v", lista, err)
	}
	if lista, err := listar(c.Dueno, true); err != nil || len(lista) != 1 || lista[0].Nombre != nombre || !lista[0].Archivada {
		t.Errorf("con los archivados: %v, %v", lista, err)
	}
	// Desde otro negocio no existe.
	otro := nuevoCatalogo(t)
	_, err = otro.m.CambiarProveedor(otro.como(t, otro.Dueno), contrato.CambiarProveedorRequestObject{
		Id: id, Params: contrato.CambiarProveedorParams{XNegocioId: otro.ID}, Body: &contrato.EtiquetaCambios{Nombre: &nombre},
	})
	c.espera(t, err, "no_existe")
}

// Si alguien archiva una categoría mientras otro le carga un producto, gana uno
// solo: nunca queda un producto activo en una categoría archivada.
func TestArchivarCategoriaMientrasSeUsa(t *testing.T) {
	c := nuevoCatalogo(t)
	for range 10 {
		categoria := c.crearCategoria(t, "Categoría "+uuid.NewString())
		var espera sync.WaitGroup
		espera.Go(func() { _, _ = c.crearProducto(t, c.Dueno, unProducto(categoria, "Producto")) })
		espera.Go(func() { _ = c.archivarCategoria(t, categoria) })
		espera.Wait()
		c.sinProductosEnArchivadas(t)
	}
}

func TestArchivarCategoriaMientrasSeImporta(t *testing.T) {
	c := nuevoCatalogo(t)
	cascos := c.crearCategoria(t, "Cascos")
	// Alguien está creando otra de las categorías de la planilla: la importación
	// la espera, a medio camino y con Cascos ya revisada.
	otra, err := c.base.Admin.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = otra.Rollback(context.Background()) }()
	if _, err := otra.Exec(t.Context(), `INSERT INTO categorias (id, negocio_id, nombre, creado_por) VALUES ($1, $2, 'Guantes', $3)`,
		uuid.New(), c.ID, c.DuenoID); err != nil {
		t.Fatal(err)
	}

	var espera sync.WaitGroup
	var alImportar, alArchivar error
	espera.Go(func() {
		_, alImportar = c.importar(t, c.Dueno, contrato.ImportacionPedida{
			Confirmar: true, Csv: "producto,categoria,precio,costo,cantidad\nCasco,Cascos,1,1,1\nGuante,Guantes,1,1,1\n",
		})
	})
	time.Sleep(200 * time.Millisecond)
	espera.Go(func() { alArchivar = c.archivarCategoria(t, cascos) })
	time.Sleep(200 * time.Millisecond)
	if err := otra.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	espera.Wait()
	c.espera(t, alImportar, "")
	c.espera(t, alArchivar, "categoria_con_productos")
	c.sinProductosEnArchivadas(t)
}

func (c catalogoDePrueba) archivarCategoria(t *testing.T, id uuid.UUID) error {
	si := true
	_, err := c.m.CambiarCategoria(c.como(t, c.Dueno), contrato.CambiarCategoriaRequestObject{
		Id: id, Params: contrato.CambiarCategoriaParams{XNegocioId: c.ID}, Body: &contrato.EtiquetaCambios{Archivada: &si},
	})
	return err
}

func (c catalogoDePrueba) sinProductosEnArchivadas(t *testing.T) {
	t.Helper()
	mal := c.base.Valor(t, `SELECT count(*) FROM productos p JOIN categorias k ON k.id = p.categoria_id
		WHERE k.negocio_id = $1 AND k.archivado_en IS NOT NULL AND p.archivado_en IS NULL`, c.ID)
	if mal != "0" {
		t.Fatal("quedó un producto activo en una categoría archivada")
	}
}
