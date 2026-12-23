package inventario_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/modulos/inventario"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/db"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

// deposito es un negocio con dos sucursales y gente de cada rol, para los tests
// de compras, ajustes, transferencias y listados.
type deposito struct {
	dbtest.Negocio
	base *dbtest.Base
	m    *inventario.Manejador

	centro, norte uuid.UUID
	// El encargado y el empleado son de centro; el del norte, de norte.
	encargado, empleado, encargadoNorte auth.Identidad
	s, m2, l                            uuid.UUID // un casco, en tres talles
}

func nuevoDeposito(t *testing.T) deposito {
	t.Helper()
	base := dbtest.Nueva(t)
	d := deposito{Negocio: base.CrearNegocio(t), base: base, m: otroManejador(t, base)}
	d.centro, d.norte = d.CrearSucursal(t, "Centro"), d.CrearSucursal(t, "Norte")
	_, d.encargado = d.CrearMiembro(t, acceso.Encargado, d.centro)
	_, d.empleado = d.CrearMiembro(t, acceso.Empleado, d.centro)
	_, d.encargadoNorte = d.CrearMiembro(t, acceso.Encargado, d.norte)
	casco := d.CrearProducto(t, "Casco", "S", "M", "L")
	d.s, d.m2, d.l = casco.Variantes[0], casco.Variantes[1], casco.Variantes[2]
	return d
}

// otroManejador tiene sus propias conexiones. Cada uno usa dos como mucho, así
// que los tests de concurrencia necesitan varios.
func otroManejador(t *testing.T, base *dbtest.Base) *inventario.Manejador {
	t.Helper()
	bd, err := db.Abrir(base.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bd.Cerrar)
	return &inventario.Manejador{Acceso: &acceso.Guardia{BD: bd}}
}

func decimalDe(texto string) decimal.Decimal { return decimal.RequireFromString(texto) }

// codigoDelProblema es el código del problema, "" si no hubo error, o el error entero si
// no es algo que se le pueda mostrar a la persona.
func codigoDelProblema(err error) string {
	var p *problema.Problema
	switch {
	case err == nil:
		return ""
	case errors.As(err, &p):
		return p.Codigo
	}
	return "error interno: " + err.Error()
}

func exigirProblema(t *testing.T, que string, err error, codigo string) {
	t.Helper()
	if codigoDelProblema(err) != codigo {
		t.Errorf("%s: dio %q, se esperaba %q", que, codigoDelProblema(err), codigo)
	}
}

// exigirSinCostos comprueba que una respuesta no lleve ninguno.
func exigirSinCostos(t *testing.T, que string, respuesta any) {
	t.Helper()
	texto, err := json.Marshal(respuesta)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(texto), "costo") || strings.Contains(string(texto), "total") {
		t.Errorf("%s muestra costos: %s", que, texto)
	}
}

func (d deposito) stockEs(t *testing.T, sucursalID, varianteID uuid.UUID, esperado string) {
	t.Helper()
	if hay := d.Stock(t, sucursalID, varianteID); hay != esperado {
		t.Errorf("hay %q, se esperaba %q", hay, esperado)
	}
}

func comprado(varianteID uuid.UUID, cantidad, costo string) contrato.CompraLineaNueva {
	return contrato.CompraLineaNueva{VarianteId: varianteID, Cantidad: decimalDe(cantidad), CostoUnitario: decimalDe(costo)}
}

func (d deposito) nuevaCompra(t *testing.T, sucursalID uuid.UUID, lineas ...contrato.CompraLineaNueva) contrato.CompraNueva {
	t.Helper()
	return contrato.CompraNueva{Id: dbtest.NuevoID(t), SucursalId: sucursalID, Lineas: lineas}
}

func (d deposito) comprar(ctx context.Context, quien auth.Identidad, pedido contrato.CompraNueva) (doc contrato.Compra, nueva bool, err error) {
	r, err := d.m.RegistrarCompra(auth.ConIdentidad(ctx, quien), contrato.RegistrarCompraRequestObject{
		Params: contrato.RegistrarCompraParams{XNegocioId: d.ID}, Body: &pedido,
	})
	switch r := r.(type) {
	case contrato.RegistrarCompra201JSONResponse:
		return contrato.Compra(r), true, err
	case contrato.RegistrarCompra200JSONResponse:
		return contrato.Compra(r), false, err
	}
	return doc, false, err
}

// compraHecha registra una como el dueño, que tiene que andar.
func (d deposito) compraHecha(t *testing.T, sucursalID uuid.UUID, lineas ...contrato.CompraLineaNueva) contrato.Compra {
	t.Helper()
	doc, _, err := d.comprar(t.Context(), d.Dueno, d.nuevaCompra(t, sucursalID, lineas...))
	if err != nil {
		t.Fatalf("registrar una compra: %v", err)
	}
	return doc
}

func (d deposito) anular(ctx context.Context, quien auth.Identidad, compraID uuid.UUID) (contrato.Compra, error) {
	r, err := d.m.AnularCompra(auth.ConIdentidad(ctx, quien), contrato.AnularCompraRequestObject{
		Id: compraID, Params: contrato.AnularCompraParams{XNegocioId: d.ID}, Body: &contrato.Motivo{Motivo: "me equivoqué"},
	})
	if err != nil {
		return contrato.Compra{}, err
	}
	return contrato.Compra(r.(contrato.AnularCompra200JSONResponse)), nil
}

func (d deposito) nuevoAjuste(t *testing.T, sucursalID, varianteID uuid.UUID, cantidad, costo string) contrato.AjusteNuevo {
	t.Helper()
	pedido := contrato.AjusteNuevo{
		Id: dbtest.NuevoID(t), SucursalId: sucursalID, VarianteId: varianteID, Cantidad: decimalDe(cantidad), Motivo: contrato.MotivoAjusteConteo,
	}
	if costo != "" {
		c := decimalDe(costo)
		pedido.CostoUnitario = &c
	}
	return pedido
}

func (d deposito) ajustar(ctx context.Context, quien auth.Identidad, pedido contrato.AjusteNuevo) (doc contrato.Ajuste, nuevo bool, err error) {
	r, err := d.m.RegistrarAjuste(auth.ConIdentidad(ctx, quien), contrato.RegistrarAjusteRequestObject{
		Params: contrato.RegistrarAjusteParams{XNegocioId: d.ID}, Body: &pedido,
	})
	switch r := r.(type) {
	case contrato.RegistrarAjuste201JSONResponse:
		return contrato.Ajuste(r), true, err
	case contrato.RegistrarAjuste200JSONResponse:
		return contrato.Ajuste(r), false, err
	}
	return doc, false, err
}

func (d deposito) nuevaTransferencia(t *testing.T, origenID, destinoID uuid.UUID, cantidad string, variantes ...uuid.UUID) contrato.TransferenciaNueva {
	t.Helper()
	pedido := contrato.TransferenciaNueva{Id: dbtest.NuevoID(t), OrigenId: origenID, DestinoId: destinoID}
	for _, v := range variantes {
		pedido.Lineas = append(pedido.Lineas, contrato.TransferenciaLineaNueva{VarianteId: v, Cantidad: decimalDe(cantidad)})
	}
	return pedido
}

func (d deposito) transferir(ctx context.Context, quien auth.Identidad, pedido contrato.TransferenciaNueva) (doc contrato.Transferencia, nueva bool, err error) {
	r, err := d.m.RegistrarTransferencia(auth.ConIdentidad(ctx, quien), contrato.RegistrarTransferenciaRequestObject{
		Params: contrato.RegistrarTransferenciaParams{XNegocioId: d.ID}, Body: &pedido,
	})
	switch r := r.(type) {
	case contrato.RegistrarTransferencia201JSONResponse:
		return contrato.Transferencia(r), true, err
	case contrato.RegistrarTransferencia200JSONResponse:
		return contrato.Transferencia(r), false, err
	}
	return doc, false, err
}

// vender saca esa cantidad de cada variante, como lo hace una venta.
func (d deposito) vender(ctx context.Context, sucursalID uuid.UUID, cantidad string, variantes ...uuid.UUID) error {
	cantidades := map[uuid.UUID]decimal.Decimal{}
	for _, v := range variantes {
		cantidades[v] = decimalDe(cantidad)
	}
	return d.m.Acceso.Escribir(auth.ConIdentidad(ctx, d.Dueno), d.ID, func(tx pgx.Tx, a acceso.Actor) error {
		_, err := d.m.Descontar(ctx, tx, a, sucursalID, uuid.New(), cantidades)
		return err
	})
}

// exigirUnoNuevo comprueba que, de varios pedidos iguales, uno solo haya creado
// el documento. Los demás recibieron el mismo.
func exigirUnoNuevo(t *testing.T, nuevos []bool) {
	t.Helper()
	creados := 0
	for _, nuevo := range nuevos {
		if nuevo {
			creados++
		}
	}
	if creados != 1 {
		t.Errorf("lo crearon %d de %d pedidos iguales", creados, len(nuevos))
	}
}

// recorrerPaginas pide de a una hasta que no hay más, y junta todo.
func recorrerPaginas[T any](t *testing.T, pedir func(despues *string) ([]T, *string, error)) []T {
	t.Helper()
	todo := []T{}
	var despues *string
	for range 50 {
		items, siguiente, err := pedir(despues)
		if err != nil {
			t.Fatalf("pedir una página: %v", err)
		}
		todo = append(todo, items...)
		if siguiente == nil {
			return todo
		}
		despues = siguiente
	}
	t.Fatal("el listado no termina nunca")
	return nil
}

func exigirLista[T comparable](t *testing.T, que string, hay []T, esperado ...T) {
	t.Helper()
	if !slices.Equal(hay, esperado) {
		t.Errorf("%s: dio %v, se esperaba %v", que, hay, esperado)
	}
}
