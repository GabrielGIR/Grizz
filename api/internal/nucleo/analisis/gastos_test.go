package analisis_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/analisis"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

func crearCategoria(ctx context.Context, m *analisis.Manejador, negocioID uuid.UUID, nombre string) (contrato.Etiqueta, error) {
	r, err := m.CrearGastoCategoria(ctx, contrato.CrearGastoCategoriaRequestObject{
		Params: contrato.CrearGastoCategoriaParams{XNegocioId: negocioID}, Body: &contrato.EtiquetaNueva{Nombre: nombre},
	})
	if err != nil {
		return contrato.Etiqueta{}, err
	}
	return contrato.Etiqueta(r.(contrato.CrearGastoCategoria201JSONResponse)), nil
}

func cambiarCategoria(ctx context.Context, m *analisis.Manejador, negocioID, id uuid.UUID, cambios contrato.EtiquetaCambios) (contrato.Etiqueta, error) {
	r, err := m.CambiarGastoCategoria(ctx, contrato.CambiarGastoCategoriaRequestObject{
		Id: id, Params: contrato.CambiarGastoCategoriaParams{XNegocioId: negocioID}, Body: &cambios,
	})
	if err != nil {
		return contrato.Etiqueta{}, err
	}
	return contrato.Etiqueta(r.(contrato.CambiarGastoCategoria200JSONResponse)), nil
}

func registrar(ctx context.Context, m *analisis.Manejador, negocioID uuid.UUID, pedido contrato.GastoNuevo) (g contrato.Gasto, nuevo bool, err error) {
	r, err := m.RegistrarGasto(ctx, contrato.RegistrarGastoRequestObject{
		Params: contrato.RegistrarGastoParams{XNegocioId: negocioID}, Body: &pedido,
	})
	switch r := r.(type) {
	case contrato.RegistrarGasto201JSONResponse:
		return contrato.Gasto(r), true, err
	case contrato.RegistrarGasto200JSONResponse:
		return contrato.Gasto(r), false, err
	}
	return g, false, err
}

func listar(ctx context.Context, m *analisis.Manejador, negocioID uuid.UUID, mes *contrato.Mes) (contrato.GastosMes, error) {
	r, err := m.ListarGastos(ctx, contrato.ListarGastosRequestObject{Params: contrato.ListarGastosParams{XNegocioId: negocioID, Mes: mes}})
	if err != nil {
		return contrato.GastosMes{}, err
	}
	return contrato.GastosMes(r.(contrato.ListarGastos200JSONResponse)), nil
}

func anular(ctx context.Context, m *analisis.Manejador, negocioID, id uuid.UUID, motivo string) (contrato.Gasto, error) {
	r, err := m.AnularGasto(ctx, contrato.AnularGastoRequestObject{
		Id: id, Params: contrato.AnularGastoParams{XNegocioId: negocioID}, Body: &contrato.Motivo{Motivo: motivo},
	})
	if err != nil {
		return contrato.Gasto{}, err
	}
	return contrato.Gasto(r.(contrato.AnularGasto200JSONResponse)), nil
}

func TestCategoriasDeGasto(t *testing.T) {
	base, m := montar(t)
	n, otro := abrir(t, base, "2025-01-10"), abrir(t, base, "2025-01-10")

	// Los nombres se ven separados por coma; las archivadas, entre paréntesis.
	ver := func(archivadas bool) string {
		t.Helper()
		r, err := m.ListarGastoCategorias(n.ctx, contrato.ListarGastoCategoriasRequestObject{
			Params: contrato.ListarGastoCategoriasParams{XNegocioId: n.ID, Archivadas: &archivadas},
		})
		if err != nil {
			t.Fatal(err)
		}
		lista := r.(contrato.ListarGastoCategorias200JSONResponse)
		if lista == nil {
			t.Error("una lista vacía tiene que ser [] y no null")
		}
		var nombres []string
		for _, c := range lista {
			if c.Archivada {
				c.Nombre = "(" + c.Nombre + ")"
			}
			nombres = append(nombres, c.Nombre)
		}
		return strings.Join(nombres, ", ")
	}

	if v := ver(true); v != "" {
		t.Errorf("un negocio nuevo tiene %q", v)
	}
	sueldos, err := crearCategoria(n.ctx, m, n.ID, " Sueldos ")
	if err != nil || sueldos.Nombre != "Sueldos" || sueldos.Archivada {
		t.Fatalf("crear: %+v, %v", sueldos, err)
	}
	alquiler, err := crearCategoria(n.ctx, m, n.ID, "alquiler")
	if err != nil {
		t.Fatal(err)
	}
	if v := ver(false); v != "alquiler, Sueldos" {
		t.Errorf("ordenadas: %q", v)
	}
	if _, err := crearCategoria(n.ctx, m, n.ID, "SUELDOS"); codigo(err) != "nombre_repetido" {
		t.Errorf("crear una repetida: %v", err)
	}
	if _, err := cambiarCategoria(n.ctx, m, n.ID, alquiler.Id, contrato.EtiquetaCambios{Nombre: puntero("sueldos")}); codigo(err) != "nombre_repetido" {
		t.Errorf("renombrar a una repetida: %v", err)
	}
	if _, err := crearCategoria(otro.ctx, m, otro.ID, "Sueldos"); err != nil {
		t.Errorf("el mismo nombre en otro negocio: %v", err)
	}
	if _, err := cambiarCategoria(otro.ctx, m, otro.ID, alquiler.Id, contrato.EtiquetaCambios{Nombre: puntero("mía")}); codigo(err) != "no_existe" {
		t.Errorf("cambiar la de otro negocio: %v", err)
	}

	if c, err := cambiarCategoria(n.ctx, m, n.ID, alquiler.Id, contrato.EtiquetaCambios{Archivada: puntero(true)}); err != nil || !c.Archivada || c.Nombre != "alquiler" {
		t.Errorf("archivar: %+v, %v", c, err)
	}
	if c, err := cambiarCategoria(n.ctx, m, n.ID, alquiler.Id, contrato.EtiquetaCambios{Nombre: puntero("Alquileres")}); err != nil || !c.Archivada {
		t.Errorf("renombrar una archivada: %+v, %v", c, err)
	}
	if v := ver(false); v != "Sueldos" {
		t.Errorf("sin las archivadas: %q", v)
	}
	if v := ver(true); v != "(Alquileres), Sueldos" {
		t.Errorf("con las archivadas: %q", v)
	}
	if c, err := cambiarCategoria(n.ctx, m, n.ID, alquiler.Id, contrato.EtiquetaCambios{Archivada: puntero(false)}); err != nil || c.Archivada {
		t.Errorf("desarchivar: %+v, %v", c, err)
	}
}

func TestRegistrarGasto(t *testing.T) {
	base, m := montar(t)
	n, otro := abrir(t, base, "2025-01-10"), abrir(t, base, "2025-01-10")
	categoria, archivada := n.categoria(t, m), n.categoria(t, m)
	if _, err := cambiarCategoria(n.ctx, m, n.ID, archivada, contrato.EtiquetaCambios{Archivada: puntero(true)}); err != nil {
		t.Fatal(err)
	}
	cerrada := n.CrearSucursal(t, "Cerrada")
	base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, cerrada)

	hoy := hora(t, "2025-01-10 10:00").Location()
	mañana := time.Now().In(hoy).AddDate(0, 0, 1).Format(time.DateOnly)

	for nombre, c := range map[string]struct {
		cambiar func(*contrato.GastoNuevo)
		codigo  string
	}{
		"de todo el negocio":          {func(*contrato.GastoNuevo) {}, ""},
		"de hoy":                      {func(g *contrato.GastoNuevo) { g.Fecha = dia(t, time.Now().In(hoy).Format(time.DateOnly)) }, ""},
		"de una sucursal":             {func(g *contrato.GastoNuevo) { g.SucursalId = &n.sucursal }, ""},
		"de antes de abrir":           {func(g *contrato.GastoNuevo) { g.Fecha = dia(t, "2024-06-01") }, ""},
		"de mañana":                   {func(g *contrato.GastoNuevo) { g.Fecha = dia(t, mañana) }, "fecha_futura"},
		"con el año mal escrito":      {func(g *contrato.GastoNuevo) { g.Fecha = dia(t, "0206-06-01") }, "fecha_muy_vieja"},
		"en cero":                     {func(g *contrato.GastoNuevo) { g.Monto = numero("0.00") }, "monto_cero"},
		"en una categoría archivada":  {func(g *contrato.GastoNuevo) { g.CategoriaId = archivada }, "categoria_archivada"},
		"en una categoría que no hay": {func(g *contrato.GastoNuevo) { g.CategoriaId = uuid.New() }, "no_existe"},
		"en la categoría de otro":     {func(g *contrato.GastoNuevo) { g.CategoriaId = otro.categoria(t, m) }, "no_existe"},
		"en la sucursal de otro":      {func(g *contrato.GastoNuevo) { g.SucursalId = &otro.sucursal }, "no_existe"},
		"en una sucursal archivada":   {func(g *contrato.GastoNuevo) { g.SucursalId = &cerrada }, "sucursal_archivada"},
		"con un UUID v4":              {func(g *contrato.GastoNuevo) { g.Id = uuid.New() }, "id_invalido"},
	} {
		t.Run(nombre, func(t *testing.T) {
			pedido := contrato.GastoNuevo{
				Id: dbtest.NuevoID(t), Fecha: dia(t, "2025-03-05"), CategoriaId: categoria, Monto: numero("1500.50"), Descripcion: puntero(" marzo "),
			}
			c.cambiar(&pedido)
			g, nuevo, err := registrar(n.ctx, m, n.ID, pedido)
			if codigo(err) != c.codigo {
				t.Fatalf("dio %v y se esperaba %q", err, c.codigo)
			}
			if err != nil {
				return
			}
			if !nuevo || g.Id != pedido.Id || !g.Monto.Equal(pedido.Monto) || !g.Fecha.Equal(pedido.Fecha.Time) || g.Descripcion != "marzo" ||
				g.Categoria.Id != categoria || g.Categoria.Nombre == "" || g.Usuario != "Persona de prueba" || g.AnuladoEn != nil {
				t.Errorf("quedó %+v", g)
			}
			if (g.SucursalId == nil) != (pedido.SucursalId == nil) {
				t.Errorf("sucursal %v", g.SucursalId)
			}
		})
	}
}

func TestReintentarUnGasto(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-01-10")
	pedido := contrato.GastoNuevo{Id: dbtest.NuevoID(t), Fecha: dia(t, "2025-03-05"), CategoriaId: n.categoria(t, m), Monto: numero("100")}

	// Cinco veces a la vez, como un celular con mala señal.
	var (
		espera sync.WaitGroup
		mu     sync.Mutex
		nuevos int
	)
	for range 5 {
		espera.Go(func() {
			g, nuevo, err := registrar(n.ctx, m, n.ID, pedido)
			if err != nil || g.Id != pedido.Id {
				t.Errorf("a la vez: %+v, %v", g, err)
			}
			mu.Lock()
			defer mu.Unlock()
			if nuevo {
				nuevos++
			}
		})
	}
	espera.Wait()
	if nuevos != 1 {
		t.Errorf("lo crearon %d pedidos", nuevos)
	}

	// Archivar la categoría no puede romper un reintento.
	if _, err := cambiarCategoria(n.ctx, m, n.ID, pedido.CategoriaId, contrato.EtiquetaCambios{Archivada: puntero(true)}); err != nil {
		t.Fatal(err)
	}
	if _, nuevo, err := registrar(n.ctx, m, n.ID, pedido); nuevo || err != nil {
		t.Errorf("el reintento: nuevo = %v, %v", nuevo, err)
	}
	pedido.Monto = numero("200")
	if _, _, err := registrar(n.ctx, m, n.ID, pedido); codigo(err) != "id_con_otro_contenido" {
		t.Errorf("mismo ID, otro monto: %v", err)
	}
	if l, err := listar(n.ctx, m, n.ID, puntero("2025-03")); err != nil || len(l.Gastos) != 1 || l.Total.String() != "100" {
		t.Errorf("quedó %+v, %v", l, err)
	}
}

func TestListarYAnularGastos(t *testing.T) {
	base, m := montar(t)
	n, otro := abrir(t, base, "2025-01-10"), abrir(t, base, "2025-01-10")
	n.gastar(t, m, "2025-02-28", "1")
	n.gastar(t, m, "2025-03-01", "10.50")
	malo := n.gastar(t, m, "2025-03-15", "1000")
	n.gastar(t, m, "2025-03-31", "20")
	n.gastar(t, m, "2025-04-01", "2")
	otro.gastar(t, m, "2025-03-10", "5000")

	anulado, err := anular(n.ctx, m, n.ID, malo.Id, " lo cargué dos veces ")
	if err != nil || anulado.AnuladoEn == nil || *anulado.MotivoAnulacion != "lo cargué dos veces" {
		t.Fatalf("anular: %+v, %v", anulado, err)
	}
	// Anularlo otra vez no cambia nada.
	otraVez, err := anular(n.ctx, m, n.ID, malo.Id, "otro motivo")
	if err != nil || !otraVez.AnuladoEn.Equal(*anulado.AnuladoEn) || *otraVez.MotivoAnulacion != *anulado.MotivoAnulacion {
		t.Errorf("anular dos veces: %+v, %v", otraVez, err)
	}
	if _, err := anular(otro.ctx, m, otro.ID, malo.Id, "no es mío"); codigo(err) != "no_existe" {
		t.Errorf("anular el de otro negocio: %v", err)
	}

	l, err := listar(n.ctx, m, n.ID, puntero("2025-03"))
	if err != nil {
		t.Fatal(err)
	}
	var montos []string
	for _, g := range l.Gastos {
		montos = append(montos, g.Monto.String())
	}
	if v := strings.Join(montos, " "); v != "20 1000 10.5" {
		t.Errorf("marzo tiene %s", v)
	}
	if l.Mes != "2025-03" || l.Total.String() != "30.5" {
		t.Errorf("mes %s, total %s: el anulado no se suma", l.Mes, l.Total)
	}

	// Sin mes, es el que está en curso.
	l, err = listar(n.ctx, m, n.ID, nil)
	esteMes := time.Now().In(hora(t, "2025-01-01 00:00").Location()).Format("2006-01")
	if err != nil || l.Mes != esteMes || l.Gastos == nil || len(l.Gastos) != 0 || !l.Total.IsZero() {
		t.Errorf("sin mes: %+v, %v", l, err)
	}
}
