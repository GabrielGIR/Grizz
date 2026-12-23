// Package problema define los errores que se le pueden mostrar al cliente.
//
// Cualquier otro error es interno: se registra en el log y al cliente le llega
// un 500 sin detalle.
package problema

// Problema es un error con su estado HTTP. Lo escribe web.EscribirError como
// application/problem+json (RFC 9457).
type Problema struct {
	Estado  int    // estado HTTP
	Codigo  string // identificador fijo, para que el front decida qué hacer
	Detalle string // texto para la persona; puede cambiar
}

func (p *Problema) Error() string { return p.Codigo + ": " + p.Detalle }

// Nuevo arma un Problema.
func Nuevo(estado int, codigo, detalle string) *Problema {
	return &Problema{Estado: estado, Codigo: codigo, Detalle: detalle}
}
