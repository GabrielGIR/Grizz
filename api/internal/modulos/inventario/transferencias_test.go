package inventario_test

import (
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

func TestRegistrarTransferencia(t *testing.T) {
	d := nuevoDeposito(t)
	d.CargarStock(t, d.centro, d.s, "10", "1000")
	d.CargarStock(t, d.norte, d.s, "10", "2000")
	d.CargarStock(t, d.centro, d.l, "5", "300.1234")

	doc, nueva, err := d.transferir(t.Context(), d.encargado, d.nuevaTransferencia(t, d.centro, d.norte, "5", d.l, d.s))
	if err != nil || !nueva {
		t.Fatalf("nueva = %v, %v", nueva, err)
	}
	if doc.Origen.Nombre != "Centro" || doc.Destino.Nombre != "Norte" || len(doc.Lineas) != 2 ||
		doc.Lineas[0].Descripcion != "Casco · L" || doc.Lineas[1].Cantidad.String() != "5" {
		t.Errorf("la transferencia es %+v", doc)
	}
	exigirSinCostos(t, "la transferencia", doc)

	// Sale al promedio del origen, que no cambia, y entra con ese costo (ADR-0008).
	d.stockEs(t, d.centro, d.s, "5.000 a 1000.0000")
	d.stockEs(t, d.norte, d.s, "15.000 a 1666.6667")
	d.stockEs(t, d.centro, d.l, "0.000 a 300.1234")
	d.stockEs(t, d.norte, d.l, "5.000 a 300.1234")
	costos := d.base.Valor(t, `SELECT string_agg(costo_unitario::text, ' ' ORDER BY id) FROM transferencia_lineas WHERE transferencia_id = $1`, doc.Id)
	if costos != "300.1234 1000.0000" {
		t.Errorf("las líneas guardaron %s", costos)
	}
	d.RevisarStock(t)
}

func TestRegistrarTransferenciaRechazos(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	d.CargarStock(t, d.centro, d.s, "2", "1000")
	d.CargarStock(t, d.norte, d.s, "2", "1000")
	d.CargarStock(t, d.centro, d.l, "2", "1000")
	cerrada := d.CrearSucursal(t, "Cerrada")
	d.CargarStock(t, cerrada, d.s, "2", "1000")
	d.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, cerrada)
	viejo := d.CrearProducto(t, "Viejo").Variantes[0]
	d.CargarStock(t, d.centro, viejo, "2", "100")
	d.base.Ejecutar(t, `UPDATE variantes SET archivado_en = now() WHERE id = $1`, viejo)

	for _, c := range []struct {
		nombre          string
		quien           auth.Identidad
		origen, destino uuid.UUID
		cantidad        string
		variantes       []uuid.UUID
		codigo          string
	}{
		{"un empleado", d.empleado, d.centro, d.norte, "1", []uuid.UUID{d.s}, "rol_no_permitido"},
		{"un encargado que se trae de otra", d.encargado, d.norte, d.centro, "1", []uuid.UUID{d.s}, "otra_sucursal"},
		{"alguien de otro negocio", ajeno.Dueno, d.centro, d.norte, "1", []uuid.UUID{d.s}, "sin_acceso"},
		{"desde otro negocio", d.Dueno, ajeno.centro, d.norte, "1", []uuid.UUID{d.s}, "no_existe"},
		{"hacia otro negocio", d.Dueno, d.centro, ajeno.centro, "1", []uuid.UUID{d.s}, "no_existe"},
		{"una variante de otro negocio", d.Dueno, d.centro, d.norte, "1", []uuid.UUID{ajeno.s}, "no_existe"},
		{"desde una archivada", d.Dueno, cerrada, d.norte, "1", []uuid.UUID{d.s}, "sucursal_archivada"},
		{"hacia una archivada", d.encargado, d.centro, cerrada, "1", []uuid.UUID{d.s}, "sucursal_archivada"},
		{"a la misma", d.Dueno, d.centro, d.centro, "1", []uuid.UUID{d.s}, "misma_sucursal"},
		{"más de lo que hay", d.Dueno, d.centro, d.norte, "3", []uuid.UUID{d.s}, "sin_stock"},
		{"una alcanza y la otra nunca hubo", d.Dueno, d.centro, d.norte, "1", []uuid.UUID{d.s, d.m2}, "sin_stock"},
		{"medio casco", d.Dueno, d.centro, d.norte, "0.5", []uuid.UUID{d.s}, "cantidad_con_decimales"},
		{"cero", d.Dueno, d.centro, d.norte, "0", []uuid.UUID{d.s}, "cantidad_en_cero"},
		{"dos veces lo mismo", d.Dueno, d.centro, d.norte, "1", []uuid.UUID{d.s, d.s}, "variante_repetida"},
		{"algo archivado", d.Dueno, d.centro, d.norte, "1", []uuid.UUID{viejo}, "variante_archivada"},
	} {
		_, _, err := d.transferir(t.Context(), c.quien, d.nuevaTransferencia(t, c.origen, c.destino, c.cantidad, c.variantes...))
		exigirProblema(t, c.nombre, err, c.codigo)
	}
	d.Vencer(t, 1)
	_, _, err := d.transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, d.centro, d.norte, "1", d.s))
	exigirProblema(t, "con la cuenta vencida", err, "solo_lectura")

	if quedaron := d.base.Valor(t, `SELECT count(*) FROM transferencias WHERE negocio_id = $1`, d.ID); quedaron != "0" {
		t.Errorf("quedaron %s transferencias", quedaron)
	}
	d.stockEs(t, d.centro, d.s, "2.000 a 1000.0000")
	d.stockEs(t, d.norte, d.s, "2.000 a 1000.0000")
	d.RevisarStock(t)
}

func TestReintentarUnaTransferencia(t *testing.T) {
	d := nuevoDeposito(t)
	d.CargarStock(t, d.centro, d.s, "2", "1000")
	pedido := d.nuevaTransferencia(t, d.centro, d.norte, "2", d.s) // todo lo que hay
	nuevas := make([]bool, 4)
	var espera sync.WaitGroup
	for i := range nuevas {
		d := d
		d.m = otroManejador(t, d.base)
		espera.Go(func() {
			doc, nueva, err := d.transferir(t.Context(), d.encargado, pedido)
			if err != nil || doc.Id != pedido.Id || len(doc.Lineas) != 1 {
				t.Errorf("a la vez: %+v, %v", doc, err)
			}
			nuevas[i] = nueva
		})
	}
	espera.Wait()
	exigirUnoNuevo(t, nuevas)
	d.stockEs(t, d.centro, d.s, "0.000 a 1000.0000")
	d.stockEs(t, d.norte, d.s, "2.000 a 1000.0000")

	pedido.Lineas = append(pedido.Lineas, contrato.TransferenciaLineaNueva{VarianteId: d.l, Cantidad: decimalDe("1")})
	_, _, err := d.transferir(t.Context(), d.encargado, pedido)
	exigirProblema(t, "el mismo ID con otra línea", err, "id_con_otro_contenido")
	d.RevisarStock(t)
}

// Van y vienen las mismas variantes entre dos sucursales, a la vez y con las
// líneas en otro orden. Ninguna puede quedar esperando a otra para siempre.
func TestTransferenciasCruzadas(t *testing.T) {
	d := nuevoDeposito(t)
	variantes := d.CrearProducto(t, "Guante", "a", "b", "c", "d", "e", "f", "g", "h").Variantes
	for _, v := range variantes {
		d.CargarStock(t, d.centro, v, "100", "10")
		d.CargarStock(t, d.norte, v, "100", "20")
	}
	alReves := slices.Clone(variantes)
	slices.Reverse(alReves)

	var espera sync.WaitGroup
	for _, c := range []struct {
		origen, destino uuid.UUID
		variantes       []uuid.UUID
	}{{d.centro, d.norte, variantes}, {d.norte, d.centro, variantes}, {d.centro, d.norte, alReves}, {d.norte, d.centro, alReves}} {
		d := d
		d.m = otroManejador(t, d.base)
		espera.Go(func() {
			for range 10 {
				if _, _, err := d.transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, c.origen, c.destino, "1", c.variantes...)); err != nil {
					t.Errorf("a la vez: %v", err)
				}
			}
		})
	}
	espera.Wait()
	cantidades := d.base.Valor(t, `SELECT string_agg(DISTINCT cantidad::text, ' ') FROM stock WHERE negocio_id = $1`, d.ID)
	if cantidades != "100.000" {
		t.Errorf("fueron y vinieron las mismas, pero quedó %s", cantidades)
	}
	d.RevisarStock(t)
}

// Lo mismo, cuando el destino todavía no tiene filas de stock que bloquear: las
// crean varios a la vez.
func TestTransferenciasADondeNuncaHubo(t *testing.T) {
	d := nuevoDeposito(t)
	gente := []deposito{d, d, d, d}
	for i := range gente {
		gente[i].m = otroManejador(t, d.base)
	}
	for range 6 {
		variantes := d.CrearProducto(t, "Guante", "a", "b", "c", "d", "e", "f").Variantes
		for _, v := range variantes {
			d.CargarStock(t, d.centro, v, "10", "10")
		}
		alReves := slices.Clone(variantes)
		slices.Reverse(alReves)
		errores := make([]error, 4)
		var espera sync.WaitGroup
		espera.Go(func() {
			_, _, errores[0] = gente[0].transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, d.centro, d.norte, "1", variantes...))
		})
		espera.Go(func() {
			_, _, errores[1] = gente[1].transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, d.centro, d.norte, "1", alReves...))
		})
		espera.Go(func() { // la vuelta: puede llegar antes de que haya algo
			_, _, errores[2] = gente[2].transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, d.norte, d.centro, "1", variantes...))
		})
		espera.Go(func() {
			lineas := []contrato.CompraLineaNueva{}
			for _, v := range alReves {
				lineas = append(lineas, comprado(v, "1", "10"))
			}
			_, _, errores[3] = gente[3].comprar(t.Context(), d.Dueno, d.nuevaCompra(t, d.norte, lineas...))
		})
		espera.Wait()
		if vuelta := codigoDelProblema(errores[2]); vuelta != "" && vuelta != "sin_stock" {
			t.Errorf("la vuelta: %v", errores[2])
		}
		for _, i := range []int{0, 1, 3} {
			if errores[i] != nil {
				t.Errorf("la operación %d: %v", i, errores[i])
			}
		}
	}
	d.RevisarStock(t)
}

func TestListarTransferencias(t *testing.T) {
	d := nuevoDeposito(t)
	ajeno := nuevoDeposito(t)
	sur := d.CrearSucursal(t, "Sur")
	for _, s := range []uuid.UUID{d.centro, d.norte, sur} {
		d.CargarStock(t, s, d.s, "10", "10")
		d.CargarStock(t, s, d.l, "10", "10")
	}
	var hechas []uuid.UUID
	for _, viaje := range [][2]uuid.UUID{{d.centro, d.norte}, {d.norte, sur}, {sur, d.centro}, {d.norte, d.centro}} {
		doc, _, err := d.transferir(t.Context(), d.Dueno, d.nuevaTransferencia(t, viaje[0], viaje[1], "1", d.l, d.s))
		if err != nil {
			t.Fatal(err)
		}
		hechas = append(hechas, doc.Id)
	}

	listar := func(quien auth.Identidad, p contrato.ListarTransferenciasParams) ([]uuid.UUID, *string, error) {
		p.XNegocioId = d.ID
		r, err := d.m.ListarTransferencias(auth.ConIdentidad(t.Context(), quien), contrato.ListarTransferenciasRequestObject{Params: p})
		if err != nil {
			return nil, nil, err
		}
		pagina := r.(contrato.ListarTransferencias200JSONResponse)
		exigirSinCostos(t, "las transferencias", pagina)
		ids := []uuid.UUID{}
		for _, doc := range pagina.Items {
			ids = append(ids, doc.Id)
			if len(doc.Lineas) != 2 || doc.Lineas[0].Descripcion != "Casco · L" || doc.Lineas[1].Descripcion != "Casco · S" {
				t.Errorf("las líneas son %+v", doc.Lineas)
			}
		}
		return ids, pagina.Siguiente, nil
	}
	recorrer := func(quien auth.Identidad, sucursalID *uuid.UUID) []uuid.UUID {
		return recorrerPaginas(t, func(despues *string) ([]uuid.UUID, *string, error) {
			una := 1
			return listar(quien, contrato.ListarTransferenciasParams{SucursalId: sucursalID, Limite: &una, Despues: despues})
		})
	}
	exigirLista(t, "el dueño, todas", recorrer(d.Dueno, nil), hechas[3], hechas[2], hechas[1], hechas[0])
	exigirLista(t, "el dueño, las de sur", recorrer(d.Dueno, &sur), hechas[2], hechas[1])
	exigirLista(t, "el encargado, las que salen o entran", recorrer(d.encargado, nil), hechas[3], hechas[2], hechas[0])
	exigirLista(t, "otro negocio", recorrer(d.Dueno, &ajeno.centro))

	_, _, err := listar(d.empleado, contrato.ListarTransferenciasParams{})
	exigirProblema(t, "un empleado", err, "rol_no_permitido")
	_, _, err = listar(d.encargado, contrato.ListarTransferenciasParams{SucursalId: &d.norte})
	exigirProblema(t, "un encargado, otra sucursal", err, "otra_sucursal")
	_, _, err = listar(ajeno.Dueno, contrato.ListarTransferenciasParams{})
	exigirProblema(t, "alguien de otro negocio", err, "sin_acceso")
	d.RevisarStock(t)
}
