// Package planes dice en qué estado está la suscripción de un negocio y qué le
// permite su plan. Son cuentas con fechas: no toca la base (ADR-0023).
package planes

import (
	"slices"
	"time"
)

// Plan es uno de los planes que se venden.
type Plan string

const (
	Basico   Plan = "basico"
	Pro      Plan = "pro"
	Avanzado Plan = "avanzado"
)

// Funcion es algo que solo incluyen algunos planes.
type Funcion string

const (
	ExportarExcel       Funcion = "exportar_excel"
	AlertasStock        Funcion = "alertas_stock"
	AjusteInflacion     Funcion = "ajuste_inflacion"
	ImportarCSV         Funcion = "importar_csv" // la importación del alta es gratis y no pasa por acá
	ActualizarPrecios   Funcion = "actualizar_precios"
	FlujoDeCaja         Funcion = "flujo_de_caja"
	Integraciones       Funcion = "integraciones"
	ComparacionPeriodos Funcion = "comparacion_periodos"
)

type limites struct {
	funciones       []Funcion
	sucursales      int
	sucursalesExtra bool // se pueden pagar sucursales de más
	usuarios        int  // sin contar al dueño; 0 = sin límite
}

// catalogo es el único lugar donde se define qué incluye cada plan. Los valores
// salen de docs/negocio/estrategia-precios.md.
var catalogo = map[Plan]limites{
	Basico: {sucursales: 1, usuarios: 2},
	Pro: {
		funciones:  []Funcion{ExportarExcel, AlertasStock, AjusteInflacion, ImportarCSV, ActualizarPrecios},
		sucursales: 1, sucursalesExtra: true, usuarios: 5,
	},
	Avanzado: {
		funciones: []Funcion{ExportarExcel, AlertasStock, AjusteInflacion, ImportarCSV, ActualizarPrecios,
			FlujoDeCaja, Integraciones, ComparacionPeriodos},
		sucursales: 2, sucursalesExtra: true,
	},
}

// Sucursales dice cuántas incluye el plan, y si se pueden pagar más (RN-33).
func (p Plan) Sucursales() (incluidas int, extra bool) {
	return catalogo[p].sucursales, catalogo[p].sucursalesExtra
}

// MaxUsuarios es cuántas personas puede haber sin contar al dueño. Si limitado
// es false, no hay tope. Sin plan, no puede haber ninguna.
func (p Plan) MaxUsuarios() (maximo int, limitado bool) {
	plan, existe := catalogo[p]
	return plan.usuarios, !existe || plan.usuarios > 0
}

// Estado de una suscripción.
type Estado string

const (
	EnPrueba   Estado = "en_prueba"
	Activa     Estado = "activa"
	Vencida    Estado = "vencida"
	BajaPedida Estado = "baja_pedida"
)

// Suscripcion son los datos de la tabla negocios que definen el plan.
type Suscripcion struct {
	PruebaHasta           time.Time
	Plan                  Plan       // "" si nunca pagó
	PlanVenceEn           *time.Time // nil si nunca pagó
	BajaSolicitadaEn      *time.Time
	SucursalesContratadas int
}

// Estado se calcula cada vez, no se guarda: así no hay una tarea que lo tenga
// que actualizar ni que se pueda olvidar de hacerlo.
func (s Suscripcion) Estado(ahora time.Time) Estado {
	switch {
	case s.BajaSolicitadaEn != nil:
		return BajaPedida
	case s.planVigente(ahora):
		return Activa
	case ahora.Before(s.PruebaHasta):
		return EnPrueba
	}
	return Vencida
}

// SoloLectura dice si hay que rechazar las escrituras con 402.
func (s Suscripcion) SoloLectura(ahora time.Time) bool {
	e := s.Estado(ahora)
	return e == Vencida || e == BajaPedida
}

// Vence es el momento en que la cuenta deja de estar vigente: lo último que
// termine entre la prueba y el plan.
func (s Suscripcion) Vence() time.Time {
	if s.PlanVenceEn != nil && s.PlanVenceEn.After(s.PruebaHasta) {
		return *s.PlanVenceEn
	}
	return s.PruebaHasta
}

// DiasVencida cuenta los días de calendario desde el vencimiento, en la zona del
// negocio. Es 0 si todavía no venció.
func (s Suscripcion) DiasVencida(ahora time.Time, zona *time.Location) int {
	if ahora.Before(s.Vence()) {
		return 0
	}
	return int(dia(ahora, zona).Sub(dia(s.Vence(), zona)).Hours() / 24)
}

// Cuánto se conservan los datos de una cuenta que no sigue.
const (
	DiasHastaAvisar = 150 // desde que venció (RN-28)
	DiasHastaBorrar = 180 // desde que venció
	DiasDeBaja      = 30  // desde que se pidió la baja (RN-30)
)

// SeBorraEn es desde cuándo se borran los datos. hay es false si la cuenta está
// al día.
func (s Suscripcion) SeBorraEn(ahora time.Time) (cuando time.Time, hay bool) {
	switch s.Estado(ahora) {
	case BajaPedida:
		return s.BajaSolicitadaEn.AddDate(0, 0, DiasDeBaja), true
	case Vencida:
		return s.Vence().AddDate(0, 0, DiasHastaBorrar), true
	}
	return time.Time{}, false
}

// PlanEfectivo es el plan que rige ahora. En la prueba es Pro; un plan pagado
// le gana a la prueba. Con la cuenta vencida sigue siendo el último que tuvo:
// lo que cambia es que queda en solo lectura.
func (s Suscripcion) PlanEfectivo(ahora time.Time) Plan {
	if !s.planVigente(ahora) && ahora.Before(s.PruebaHasta) {
		return Pro
	}
	return s.Plan
}

// Puede dice si el plan incluye f. No mira el rol de la persona ni si la cuenta
// está en solo lectura: son otras preguntas, con otros errores.
func (s Suscripcion) Puede(f Funcion, ahora time.Time) bool {
	return slices.Contains(s.Funciones(ahora), f)
}

// Funciones son todas las que incluye el plan que rige ahora.
func (s Suscripcion) Funciones(ahora time.Time) []Funcion {
	return catalogo[s.PlanEfectivo(ahora)].funciones
}

// MaxSucursales es cuántas sucursales activas puede tener el negocio (RN-33).
func (s Suscripcion) MaxSucursales(ahora time.Time) int {
	incluidas, extra := s.PlanEfectivo(ahora).Sucursales()
	if !extra {
		return incluidas
	}
	return max(incluidas, s.SucursalesContratadas)
}

// MaxUsuarios es el tope del plan que rige ahora (ver Plan.MaxUsuarios).
func (s Suscripcion) MaxUsuarios(ahora time.Time) (maximo int, limitado bool) {
	return s.PlanEfectivo(ahora).MaxUsuarios()
}

// FinDePrueba es cuándo termina la prueba de un negocio creado ahora: al final
// del día 30, en su zona horaria (RN-27).
func FinDePrueba(creado time.Time, zona *time.Location) time.Time {
	a, m, d := creado.In(zona).Date()
	fin := time.Date(a, m, d+31, 0, 0, 0, 0, zona) // las 0:00 del día siguiente
	// Donde hay horario de verano, el mes en que termina dura una hora más, y la
	// base no acepta más de 31 días justos (0002_negocios.sql).
	if tope := creado.Add(31 * 24 * time.Hour); fin.After(tope) {
		return tope
	}
	return fin
}

func (s Suscripcion) planVigente(ahora time.Time) bool {
	return s.Plan != "" && s.PlanVenceEn != nil && ahora.Before(*s.PlanVenceEn)
}

// dia devuelve la fecha de t en esa zona, como medianoche UTC. En UTC todos los
// días duran 24 horas; en una zona con horario de verano, no.
func dia(t time.Time, zona *time.Location) time.Time {
	a, m, d := t.In(zona).Date()
	return time.Date(a, m, d, 0, 0, 0, 0, time.UTC)
}
