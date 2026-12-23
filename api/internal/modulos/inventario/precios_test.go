package inventario_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/auth"
)

func (c catalogoDePrueba) fijarPrecios(t *testing.T, quien auth.Identidad, precios ...contrato.PrecioNuevo) (int, error) {
	t.Helper()
	r, err := c.m.FijarPrecios(c.como(t, quien), contrato.FijarPreciosRequestObject{
		Params: contrato.FijarPreciosParams{XNegocioId: c.ID}, Body: &contrato.PreciosNuevos{Precios: precios},
	})
	if err != nil {
		return 0, err
	}
	return r.(contrato.FijarPrecios200JSONResponse).Cambiados, nil
}

// unPrecio arma un cambio. Sin anterior, no se controla cuál había.
func unPrecio(sucursal, variante uuid.UUID, precio, anterior string) contrato.PrecioNuevo {
	p := contrato.PrecioNuevo{SucursalId: sucursal, VarianteId: variante, Precio: numeroDePrueba(precio)}
	if anterior != "" {
		visto := numeroDePrueba(anterior)
		p.Anterior = &visto
	}
	return p
}

func TestFijarPrecios(t *testing.T) {
	c := nuevoCatalogo(t)
	casco := c.CrearProducto(t, "Casco", "M", "L")
	m, l := casco.Variantes[0], casco.Variantes[1]
	ajeno := nuevoCatalogo(t)
	deOtro := ajeno.CrearProducto(t, "Ajeno").Variantes[0]
	cerrada := c.CrearSucursal(t, "Cerrada")
	c.base.Ejecutar(t, `UPDATE sucursales SET archivado_en = now() WHERE id = $1`, cerrada)
	c.PonerPrecio(t, c.centro, m, "100")

	casos := []struct {
		nombre    string
		quien     auth.Identidad
		precios   []contrato.PrecioNuevo
		codigo    string
		cambiados int
	}{
		{"empleado", c.empleado, []contrato.PrecioNuevo{unPrecio(c.centro, m, "1", "")}, "rol_no_permitido", 0},
		{"encargado en otra sucursal", c.encargado, []contrato.PrecioNuevo{unPrecio(c.centro, m, "1", ""), unPrecio(c.norte, m, "1", "")}, "otra_sucursal", 0},
		{"sucursal de otro negocio", c.Dueno, []contrato.PrecioNuevo{unPrecio(ajeno.centro, m, "1", "")}, "no_existe", 0},
		{"sucursal archivada", c.Dueno, []contrato.PrecioNuevo{unPrecio(cerrada, m, "1", "")}, "sucursal_archivada", 0},
		{"variante de otro negocio", c.Dueno, []contrato.PrecioNuevo{unPrecio(c.centro, m, "1", ""), unPrecio(c.centro, deOtro, "1", "")}, "no_existe", 0},
		{"variante de otro negocio, con anterior", c.Dueno, []contrato.PrecioNuevo{unPrecio(c.centro, deOtro, "1", "5")}, "no_existe", 0},
		{"repetido", c.Dueno, []contrato.PrecioNuevo{unPrecio(c.centro, m, "1", ""), unPrecio(c.norte, m, "1", ""), unPrecio(c.centro, m, "2", "")}, "precio_repetido", 0},
		{"anterior viejo", c.Dueno, []contrato.PrecioNuevo{unPrecio(c.centro, m, "1", "99"), unPrecio(c.norte, m, "1", "")}, "precio_cambio", 0},
		{"anterior donde no había", c.Dueno, []contrato.PrecioNuevo{unPrecio(c.centro, l, "1", "99")}, "precio_cambio", 0},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			_, err := c.fijarPrecios(t, caso.quien, caso.precios...)
			c.espera(t, err, caso.codigo)
		})
	}
	// Todo o nada: ninguno de esos cambió nada.
	if todos := c.base.Valor(t, `SELECT string_agg(precio::text, ' ') FROM precios WHERE negocio_id = $1`, c.ID); todos != "100.00" {
		t.Errorf("después de los rechazos quedaron %q", todos)
	}

	n, err := c.fijarPrecios(t, c.encargado, unPrecio(c.centro, m, "110.50", "100.0"), unPrecio(c.centro, l, "120", ""))
	if err != nil || n != 2 || c.precioEn(t, c.centro, m) != "110.50" || c.precioEn(t, c.centro, l) != "120.00" {
		t.Errorf("el encargado cambió %d, %v", n, err)
	}
	n, err = c.fijarPrecios(t, c.Dueno, unPrecio(c.centro, m, "110.5", ""), unPrecio(c.norte, l, "130", ""))
	if err != nil || n != 1 {
		t.Errorf("uno igual y uno nuevo: cambió %d, %v", n, err)
	}

	_, err = c.fijarPrecios(t, c.Dueno, unPrecio(c.centro, m, "1", "7"), unPrecio(c.centro, l, "1", "120"), unPrecio(c.norte, m, "1", "7"))
	p := c.espera(t, err, "precio_cambio")
	if p == nil || len(p.Lista) != 1 || p.Lista[0] != "Casco · M" {
		t.Errorf("la lista de lo que cambió: %+v", p)
	}

	// Cambiar precios sueltos no es de Pro, pero necesita la cuenta al día.
	c.Contratar(t, "basico", 1)
	_, err = c.fijarPrecios(t, c.Dueno, unPrecio(c.centro, m, "200", ""))
	c.espera(t, err, "")
	c.Vencer(t, 1)
	_, err = c.fijarPrecios(t, c.Dueno, unPrecio(c.centro, m, "300", ""))
	c.espera(t, err, "solo_lectura")
}

// Dos personas confirman a la vez el mismo aumento, con las variantes en distinto
// orden: una gana, la otra se entera, y ninguna queda trabada.
func TestFijarPreciosALaVez(t *testing.T) {
	c := nuevoCatalogo(t)
	casco := c.CrearProducto(t, "Casco", "S", "M", "L")
	for vuelta := range 10 {
		for _, v := range casco.Variantes {
			c.PonerPrecio(t, c.centro, v, "100")
		}
		pedidos := [2][]contrato.PrecioNuevo{}
		for i := range casco.Variantes {
			pedidos[0] = append(pedidos[0], unPrecio(c.centro, casco.Variantes[i], "110", "100"))
			pedidos[1] = append(pedidos[1], unPrecio(c.centro, casco.Variantes[2-i], "120", "100"))
		}
		var espera sync.WaitGroup
		var fallas [2]error
		for i := range pedidos {
			espera.Go(func() { _, fallas[i] = c.fijarPrecios(t, c.Dueno, pedidos[i]...) })
		}
		espera.Wait()
		perdio := fallas[0]
		if perdio == nil {
			perdio = fallas[1]
		}
		c.espera(t, perdio, "precio_cambio")
		if fallas[0] != nil && fallas[1] != nil {
			t.Fatalf("vuelta %d: fallaron los dos: %v, %v", vuelta, fallas[0], fallas[1])
		}
		if distintos := c.base.Valor(t, `SELECT count(DISTINCT precio) FROM precios WHERE negocio_id = $1`, c.ID); distintos != "1" {
			t.Fatalf("vuelta %d: se mezclaron los dos cambios", vuelta)
		}
	}
}

func TestSimularAumento(t *testing.T) {
	c := nuevoCatalogo(t)
	casco, guantes := c.CrearProducto(t, "Casco", "M", "L"), c.CrearProducto(t, "Guantes")
	c.PonerPrecio(t, c.centro, casco.Variantes[0], "1000")
	c.PonerPrecio(t, c.norte, casco.Variantes[0], "2000")
	c.PonerPrecio(t, c.centro, guantes.Variantes[0], "333.33") // el talle L no tiene precio
	c.CargarStock(t, c.centro, casco.Variantes[0], "1", "600")
	viejo := c.CrearProducto(t, "Viejo")
	c.PonerPrecio(t, c.centro, viejo.Variantes[0], "1")
	c.base.Ejecutar(t, `UPDATE productos SET archivado_en = now() WHERE id = $1`, viejo.ID)

	simular := func(t *testing.T, quien auth.Identidad, b contrato.AumentoPedido) (string, error) {
		t.Helper()
		r, err := c.m.SimularAumento(c.como(t, quien), contrato.SimularAumentoRequestObject{Params: contrato.SimularAumentoParams{XNegocioId: c.ID}, Body: &b})
		if err != nil {
			return "", err
		}
		lista := r.(contrato.SimularAumento200JSONResponse).Precios
		if lista == nil {
			t.Error("la lista es nil: saldría null")
		}
		var textos []string
		for _, p := range lista {
			textos = append(textos, p.Descripcion+" "+p.Anterior.String()+">"+p.Nuevo.String())
		}
		if texto, _ := json.Marshal(lista); quien != c.Dueno && strings.Contains(string(texto), "costo") {
			t.Errorf("le llega el costo: %s", texto)
		} else if quien == c.Dueno && len(lista) > 0 && lista[0].CostoPromedio == nil {
			t.Error("al dueño no le llega el costo")
		}
		return strings.Join(textos, "|"), nil
	}
	pedido := func(porcentaje string, redondeo contrato.Redondeo) contrato.AumentoPedido {
		return contrato.AumentoPedido{Porcentaje: numeroDePrueba(porcentaje), RedondearA: &redondeo}
	}
	enCentro, enNorte, porCategoria, porProducto, ninguno := pedido("10", 0), pedido("10", 0), pedido("10", 0), pedido("10", 0), pedido("10", 0)
	enCentro.SucursalId, enNorte.SucursalId = &c.centro, &c.norte
	porCategoria.CategoriaId = &guantes.CategoriaID
	porProducto.ProductoIds, ninguno.ProductoIds = &[]uuid.UUID{casco.ID}, &[]uuid.UUID{}

	casos := map[string]struct {
		quien    auth.Identidad
		pedido   contrato.AumentoPedido
		esperado string
		codigo   string
	}{
		"dueño, en todas":             {c.Dueno, pedido("10", 0), "Casco · M 1000>1100|Casco · M 2000>2200|Guantes 333.33>366.66", ""},
		"encargado, en la suya":       {c.encargado, pedido("12.7", 10), "Casco · M 1000>1130|Guantes 333.33>380", ""},
		"una sucursal":                {c.Dueno, enNorte, "Casco · M 2000>2200", ""},
		"una categoría":               {c.Dueno, porCategoria, "Guantes 333.33>366.66", ""},
		"un producto":                 {c.encargado, porProducto, "Casco · M 1000>1100", ""},
		"ningún producto":             {c.Dueno, ninguno, "", ""},
		"una baja, a la centena":      {c.encargado, pedido("-12.5", 100), "Casco · M 1000>900|Guantes 333.33>300", ""},
		"los bordes entran":           {c.encargado, pedido("-90", 0), "Casco · M 1000>100|Guantes 333.33>33.33", ""},
		"menos de -90":                {c.Dueno, pedido("-90.01", 0), "", "porcentaje_invalido"},
		"más de 1000":                 {c.Dueno, pedido("1000.01", 0), "", "porcentaje_invalido"},
		"encargado, en otra sucursal": {c.encargado, enNorte, "", "otra_sucursal"},
		"empleado":                    {c.empleado, enCentro, "", "rol_no_permitido"},
	}
	antes := c.base.Valor(t, `SELECT string_agg(precio::text, ' ' ORDER BY precio) FROM precios WHERE negocio_id = $1`, c.ID)
	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			salio, err := simular(t, caso.quien, caso.pedido)
			c.espera(t, err, caso.codigo)
			if salio != caso.esperado {
				t.Errorf("salió %q, se esperaba %q", salio, caso.esperado)
			}
		})
	}
	// CU-20: nada cambia hasta confirmar.
	if despues := c.base.Valor(t, `SELECT string_agg(precio::text, ' ' ORDER BY precio) FROM precios WHERE negocio_id = $1`, c.ID); despues != antes {
		t.Errorf("la vista previa cambió los precios: %q", despues)
	}
	c.Contratar(t, "basico", 1)
	_, err := simular(t, c.Dueno, enCentro)
	c.espera(t, err, "funcion_no_incluida")
	c.Contratar(t, "pro", 1)
	_, err = simular(t, c.encargado, enCentro)
	c.espera(t, err, "")
}

func TestSugerirPrecios(t *testing.T) {
	c := nuevoCatalogo(t)
	casco, guantes := c.CrearProducto(t, "Casco"), c.CrearProducto(t, "Guantes")
	c.CargarStock(t, c.centro, casco.Variantes[0], "1", "600")
	c.PonerPrecio(t, c.centro, casco.Variantes[0], "700")
	c.PonerPrecio(t, c.centro, guantes.Variantes[0], "100") // sin costo: queda afuera
	c.CargarStock(t, c.norte, guantes.Variantes[0], "1", "33.3333")
	c.base.Ejecutar(t, `UPDATE productos SET alicuota_iva = 10.5 WHERE id = $1`, guantes.ID)

	sugerir := func(quien auth.Identidad, margen string, redondeo contrato.Redondeo) (string, error) {
		r, err := c.m.SugerirPrecios(c.como(t, quien), contrato.SugerirPreciosRequestObject{
			Params: contrato.SugerirPreciosParams{XNegocioId: c.ID}, Body: &contrato.SugerenciaPedida{Margen: numeroDePrueba(margen), RedondearA: &redondeo},
		})
		if err != nil {
			return "", err
		}
		var textos []string
		for _, p := range r.(contrato.SugerirPrecios200JSONResponse).Precios {
			anterior := "nada"
			if p.Anterior != nil {
				anterior = p.Anterior.String()
			}
			textos = append(textos, p.Descripcion+" "+p.CostoPromedio.String()+": "+anterior+">"+p.Nuevo.String())
		}
		return strings.Join(textos, "|"), nil
	}
	revisar := func(margen string, redondeo contrato.Redondeo, esperado string) {
		t.Helper()
		if salio, err := sugerir(c.Dueno, margen, redondeo); err != nil || salio != esperado {
			t.Errorf("margen %s: salió %q, %v, se esperaba %q", margen, salio, err, esperado)
		}
	}
	revisar("40", 0, "Casco 600: 700>1000|Guantes 33.3333: nada>55.56")
	revisar("0", 0, "Casco 600: 700>600|Guantes 33.3333: nada>33.33")
	revisar("95", 100, "Casco 600: 700>12000|Guantes 33.3333: nada>700")
	// Un Responsable Inscripto carga el costo sin IVA y cobra con IVA (RN-32).
	c.base.Ejecutar(t, `UPDATE negocios SET condicion_iva = 'responsable_inscripto' WHERE id = $1`, c.ID)
	revisar("40", 0, "Casco 600: 700>1210|Guantes 33.3333: nada>61.39")

	_, err := sugerir(c.encargado, "40", 0)
	c.espera(t, err, "rol_no_permitido")
	_, err = sugerir(c.empleado, "40", 0)
	c.espera(t, err, "rol_no_permitido")
	_, err = sugerir(c.Dueno, "95.01", 0)
	c.espera(t, err, "margen_invalido")
	_, err = sugerir(c.Dueno, "-1", 0)
	c.espera(t, err, "margen_invalido")
	c.Contratar(t, "basico", 1)
	_, err = sugerir(c.Dueno, "40", 0)
	c.espera(t, err, "funcion_no_incluida")
}
