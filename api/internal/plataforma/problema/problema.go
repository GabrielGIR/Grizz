// Package problema define los errores que se le pueden mostrar al cliente.
//
// Cualquier otro error es interno: se registra en el log y al cliente le llega
// un 500 sin detalle.
package problema

import "github.com/google/uuid"

// Problema es un error con su estado HTTP. Lo escribe web.EscribirError como
// application/problem+json (RFC 9457).
type Problema struct {
	Estado  int    // estado HTTP
	Codigo  string // identificador fijo, para que el front decida qué hacer
	Detalle string // texto para la persona; puede cambiar

	VarianteID *uuid.UUID // la variante del problema, si es de una sola
	Lista      []string   // los motivos, cuando son varios
}

func (p *Problema) Error() string { return p.Codigo + ": " + p.Detalle }

// Is compara por código: errors.Is(err, ErrX) sigue andando aunque el error
// lleve además una variante o una lista.
func (p *Problema) Is(otro error) bool {
	o, ok := otro.(*Problema)
	return ok && o.Codigo == p.Codigo
}

// Nuevo arma un Problema.
func Nuevo(estado int, codigo, detalle string) *Problema {
	return &Problema{Estado: estado, Codigo: codigo, Detalle: detalle}
}

// ConDetalle devuelve una copia con otro texto.
func (p *Problema) ConDetalle(detalle string) *Problema {
	c := *p
	c.Detalle = detalle
	return &c
}

// ConVariante devuelve una copia que dice qué variante causó el problema.
func (p *Problema) ConVariante(id uuid.UUID) *Problema {
	c := *p
	c.VarianteID = &id
	return &c
}

// ConLista devuelve una copia con todos los motivos.
func (p *Problema) ConLista(motivos []string) *Problema {
	c := *p
	c.Lista = motivos
	return &c
}
