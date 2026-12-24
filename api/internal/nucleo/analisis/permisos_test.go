package analisis_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/dbtest"
)

// Cada operación, según quién la pide y cómo está la cuenta. "" es que anda.
func TestPermisos(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-01-10")
	_, encargado := n.CrearMiembro(t, "encargado", n.sucursal)
	_, empleado := n.CrearMiembro(t, "empleado", n.sucursal)
	ajeno := base.CrearNegocio(t).Dueno
	categoria := n.categoria(t, m)
	gasto := n.gastar(t, m, "2025-03-10", "100")

	conExpresado := func(e contrato.VerDashboardParamsExpresado) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := ver(ctx, m, n.ID, puntero("2025-03"), e)
			return err
		}
	}
	excel := func(ctx context.Context) error {
		_, err := m.DescargarExcel(ctx, contrato.DescargarExcelRequestObject{Params: contrato.DescargarExcelParams{XNegocioId: n.ID, Mes: puntero("2025-03")}})
		return err
	}
	operaciones := []struct {
		nombre       string
		hacer        func(context.Context) error
		escribe      bool
		dePro        bool
		delEncargado bool
	}{
		{nombre: "listar categorías", hacer: func(ctx context.Context) error {
			_, err := m.ListarGastoCategorias(ctx, contrato.ListarGastoCategoriasRequestObject{Params: contrato.ListarGastoCategoriasParams{XNegocioId: n.ID}})
			return err
		}},
		{nombre: "crear categoría", escribe: true, hacer: func(ctx context.Context) error {
			_, err := crearCategoria(ctx, m, n.ID, uuid.NewString())
			return err
		}},
		{nombre: "cambiar categoría", escribe: true, hacer: func(ctx context.Context) error {
			_, err := cambiarCategoria(ctx, m, n.ID, categoria, contrato.EtiquetaCambios{Archivada: puntero(false)})
			return err
		}},
		{nombre: "listar gastos", hacer: func(ctx context.Context) error {
			_, err := listar(ctx, m, n.ID, puntero("2025-03"))
			return err
		}},
		{nombre: "registrar gasto", escribe: true, hacer: func(ctx context.Context) error {
			_, _, err := registrar(ctx, m, n.ID, contrato.GastoNuevo{Id: dbtest.NuevoID(t), Fecha: dia(t, "2025-03-05"), CategoriaId: categoria, Monto: numero("1")})
			return err
		}},
		{nombre: "anular gasto", escribe: true, hacer: func(ctx context.Context) error {
			_, err := anular(ctx, m, n.ID, gasto.Id, "error")
			return err
		}},
		{nombre: "dashboard en pesos", hacer: conExpresado("pesos")},
		{nombre: "dashboard en pesos reales", dePro: true, hacer: conExpresado("reales")},
		{nombre: "dashboard al oficial", dePro: true, hacer: conExpresado("oficial")},
		{nombre: "dashboard al blue", dePro: true, hacer: conExpresado("blue")},
		{nombre: "excel", dePro: true, hacer: excel},
		{nombre: "reporte del día", delEncargado: true, hacer: func(ctx context.Context) error {
			_, err := verDia(ctx, m, n.ID, nil, nil)
			return err
		}},
	}
	probar := func(cuenta, quien string, i auth.Identidad, esperado func(k int) string) {
		t.Helper()
		for k, o := range operaciones {
			if err := o.hacer(auth.ConIdentidad(t.Context(), i)); codigo(err) != esperado(k) {
				t.Errorf("%s, %s, %s: dio %q y se esperaba %q", cuenta, quien, o.nombre, codigo(err), esperado(k))
			}
		}
	}

	probar("con Pro", "el dueño", n.Dueno, func(int) string { return "" })
	probar("con Pro", "el encargado", encargado, func(k int) string {
		if operaciones[k].delEncargado {
			return ""
		}
		return "rol_no_permitido"
	})
	probar("con Pro", "el empleado", empleado, func(int) string { return "rol_no_permitido" })
	probar("con Pro", "alguien de otro negocio", ajeno, func(int) string { return "sin_acceso" })

	base.Ejecutar(t, `UPDATE negocios SET plan = 'basico' WHERE id = $1`, n.ID)
	probar("con Básico", "el dueño", n.Dueno, func(k int) string {
		if operaciones[k].dePro {
			return "funcion_no_incluida"
		}
		return ""
	})

	// Vencida se sigue viendo todo lo del último plan, y no se carga nada (RN-28).
	base.Ejecutar(t, `UPDATE negocios SET plan = 'pro', plan_vence_en = now() - interval '1 day' WHERE id = $1`, n.ID)
	probar("vencida", "el dueño", n.Dueno, func(k int) string {
		if operaciones[k].escribe {
			return "solo_lectura"
		}
		return ""
	})
}

// Repetir el gasto de otro, sabiendo su ID, no sirve para leerlo ni para averiguar
// si es igual.
func TestReintentarElGastoDeOtro(t *testing.T) {
	base, m := montar(t)
	n := abrir(t, base, "2025-01-10")
	_, encargado := n.CrearMiembro(t, "encargado", n.sucursal)
	pedido := contrato.GastoNuevo{Id: dbtest.NuevoID(t), Fecha: dia(t, "2025-03-05"), CategoriaId: n.categoria(t, m), Monto: numero("100")}
	if _, _, err := registrar(n.ctx, m, n.ID, pedido); err != nil {
		t.Fatal(err)
	}
	if g, _, err := registrar(auth.ConIdentidad(t.Context(), encargado), m, n.ID, pedido); codigo(err) != "id_con_otro_contenido" || g.Id != uuid.Nil {
		t.Errorf("el encargado recibió %+v, %v", g, err)
	}
}
