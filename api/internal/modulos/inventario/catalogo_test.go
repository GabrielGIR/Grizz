package inventario_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// catalogoDePrueba es un negocio con dos sucursales, y un encargado y un empleado
// en Centro.
type catalogoDePrueba struct {
	dbtest.Negocio
	base          *dbtest.Base
	m             *inventario.Manejador
	centro, norte uuid.UUID
	encargado     auth.Identidad
	empleado      auth.Identidad
	encargadoDos  auth.Identidad // en Norte
}

func nuevoCatalogo(t *testing.T) catalogoDePrueba {
	t.Helper()
	base := dbtest.Nueva(t)
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	c := catalogoDePrueba{Negocio: base.CrearNegocio(t), base: base, m: &inventario.Manejador{Acceso: &acceso.Guardia{BD: bd}}}
	c.centro, c.norte = c.CrearSucursal(t, "Centro"), c.CrearSucursal(t, "Norte")
	_, c.encargado = c.CrearMiembro(t, acceso.Encargado, c.centro)
	_, c.empleado = c.CrearMiembro(t, acceso.Empleado, c.centro)
	_, c.encargadoDos = c.CrearMiembro(t, acceso.Encargado, c.norte)
	return c
}

func (c catalogoDePrueba) como(t *testing.T, quien auth.Identidad) context.Context {
	return auth.ConIdentidad(t.Context(), quien)
}

// espera controla el código del error. "" es que no tiene que haber ninguno.
func (c catalogoDePrueba) espera(t *testing.T, err error, codigo string) *problema.Problema {
	t.Helper()
	var p *problema.Problema
	errors.As(err, &p)
	switch {
	case err == nil && codigo == "":
	case p == nil || p.Codigo != codigo:
		t.Errorf("error = %v, se esperaba %q", err, codigo)
	}
	return p
}

func (c catalogoDePrueba) crearCategoria(t *testing.T, nombre string) uuid.UUID {
	t.Helper()
	r, err := c.m.CrearCategoria(c.como(t, c.Dueno), contrato.CrearCategoriaRequestObject{
		Params: contrato.CrearCategoriaParams{XNegocioId: c.ID}, Body: &contrato.EtiquetaNueva{Nombre: nombre},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r.(contrato.CrearCategoria201JSONResponse).Id
}

func (c catalogoDePrueba) crearProducto(t *testing.T, quien auth.Identidad, p contrato.ProductoNuevo) (contrato.Producto, error) {
	t.Helper()
	r, err := c.m.CrearProducto(c.como(t, quien), contrato.CrearProductoRequestObject{Params: contrato.CrearProductoParams{XNegocioId: c.ID}, Body: &p})
	if err != nil {
		return contrato.Producto{}, err
	}
	return contrato.Producto(r.(contrato.CrearProducto201JSONResponse)), nil
}

func (c catalogoDePrueba) verProducto(t *testing.T, quien auth.Identidad, id uuid.UUID) (contrato.Producto, error) {
	t.Helper()
	r, err := c.m.VerProducto(c.como(t, quien), contrato.VerProductoRequestObject{Id: id, Params: contrato.VerProductoParams{XNegocioId: c.ID}})
	if err != nil {
		return contrato.Producto{}, err
	}
	return contrato.Producto(r.(contrato.VerProducto200JSONResponse)), nil
}

func (c catalogoDePrueba) cambiarProducto(t *testing.T, quien auth.Identidad, id uuid.UUID, b contrato.ProductoCambios) (contrato.Producto, error) {
	t.Helper()
	r, err := c.m.CambiarProducto(c.como(t, quien), contrato.CambiarProductoRequestObject{
		Id: id, Params: contrato.CambiarProductoParams{XNegocioId: c.ID}, Body: &b,
	})
	if err != nil {
		return contrato.Producto{}, err
	}
	return contrato.Producto(r.(contrato.CambiarProducto200JSONResponse)), nil
}

func (c catalogoDePrueba) agregarVariante(t *testing.T, quien auth.Identidad, producto uuid.UUID, v contrato.VarianteNueva) (contrato.Producto, error) {
	t.Helper()
	r, err := c.m.AgregarVariante(c.como(t, quien), contrato.AgregarVarianteRequestObject{
		Id: producto, Params: contrato.AgregarVarianteParams{XNegocioId: c.ID}, Body: &v,
	})
	if err != nil {
		return contrato.Producto{}, err
	}
	return contrato.Producto(r.(contrato.AgregarVariante201JSONResponse)), nil
}

func (c catalogoDePrueba) cambiarVariante(t *testing.T, quien auth.Identidad, id uuid.UUID, b contrato.VarianteCambios) (contrato.Producto, error) {
	t.Helper()
	r, err := c.m.CambiarVariante(c.como(t, quien), contrato.CambiarVarianteRequestObject{
		Id: id, Params: contrato.CambiarVarianteParams{XNegocioId: c.ID}, Body: &b,
	})
	if err != nil {
		return contrato.Producto{}, err
	}
	return contrato.Producto(r.(contrato.CambiarVariante200JSONResponse)), nil
}

// precioEn devuelve el precio guardado, o "" si no tiene.
func (c catalogoDePrueba) precioEn(t *testing.T, sucursal, variante uuid.UUID) string {
	t.Helper()
	return c.base.Valor(t, `SELECT precio FROM precios WHERE negocio_id = $1 AND sucursal_id = $2 AND variante_id = $3`, c.ID, sucursal, variante)
}

func numeroDePrueba(texto string) decimal.Decimal { return decimal.RequireFromString(texto) }
