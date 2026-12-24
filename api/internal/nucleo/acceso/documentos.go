package acceso

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso/sqlcgen"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/ids"
	"github.com/GabrielGIR/Grizz/api/internal/plataforma/problema"
)

var (
	// ErrRepetido lo devuelve Documento.Crear cuando su INSERT ... ON CONFLICT
	// (id) DO NOTHING no insertó: otro request igual llegó primero.
	ErrRepetido = problema.Nuevo(http.StatusConflict, "id_en_uso", "ese ID ya está en uso")

	// ErrOtroContenido: ese ID ya se usó, para un pedido distinto o de otra persona.
	ErrOtroContenido = problema.Nuevo(http.StatusUnprocessableEntity, "id_con_otro_contenido",
		"esto ya se había registrado, con otros datos: fijate en la lista antes de cargarlo de nuevo")
)

// Documento dice cómo se busca, se crea y se lee un documento (una venta, una
// compra...) para que CrearDocumento lo registre una sola vez.
type Documento[T any] struct {
	// Hash busca el hash_pedido de ese ID. Sin filas devuelve pgx.ErrNoRows.
	Hash func(ctx context.Context, tx pgx.Tx) ([]byte, error)
	// Crear lo registra, o devuelve ErrRepetido si el ID ya estaba.
	Crear func(ctx context.Context, tx pgx.Tx, a Actor, hash []byte) error
	// Leer lo devuelve ya registrado. Controla que la persona lo pueda ver.
	Leer func(ctx context.Context, tx pgx.Tx, a Actor) (T, error)
}

// CrearDocumento registra un documento cuyo ID generó el cliente. Repetir el
// mismo pedido, incluso al mismo tiempo, devuelve el que ya estaba y no crea
// otro: así un celular con mala señal puede reintentar sin miedo (ADR-0026).
//
// nuevo dice si lo creó este pedido (201) o ya estaba (200).
func CrearDocumento[T any](ctx context.Context, g *Guardia, negocioID, id uuid.UUID, pedido any, d Documento[T]) (doc T, nuevo bool, err error) {
	// Primero se busca. Un reintento tiene que devolver lo registrado aunque
	// desde entonces haya cambiado un precio o se haya acabado el stock.
	var hash []byte
	leerExistente := func(tx pgx.Tx, a Actor) (err error) {
		if hash, err = hashDe(a, pedido); err != nil {
			return err
		}
		anterior, err := d.Hash(ctx, tx)
		if err != nil {
			return err
		}
		if !bytes.Equal(anterior, hash) {
			return ErrOtroContenido
		}
		doc, err = d.Leer(ctx, tx, a)
		return err
	}

	creando := false
	err = g.Escribir(ctx, negocioID, func(tx pgx.Tx, a Actor) error {
		err := leerExistente(tx, a)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err // lo encontró, o falló
		}
		if err := ids.Validar(id, time.Now()); err != nil {
			return err
		}
		creando = true
		if err := d.Crear(ctx, tx, a, hash); err != nil {
			return err
		}
		nuevo = true
		doc, err = d.Leer(ctx, tx, a)
		return err
	})
	if err == nil || !creando {
		return doc, nuevo, err
	}

	// Puede ser el mismo pedido mandado dos veces a la vez, y que este haya
	// perdido: la venta falla por falta de stock porque la otra se llevó lo último.
	// Decir que falló sería mentira, así que se devuelve lo que registró el otro.
	// Lo que hizo este ya se deshizo: no gastó un número ni movió stock.
	existente := g.Leer(ctx, negocioID, leerExistente)
	if existente == nil || errors.Is(err, ErrRepetido) && !errors.Is(existente, pgx.ErrNoRows) {
		return doc, false, existente
	}
	return doc, false, err
}

// SiguienteNumero le da su número a un documento. tipo es "venta", "devolucion" o
// "compra": cada uno se numera aparte, en cada sucursal.
func (a Actor) SiguienteNumero(ctx context.Context, tx pgx.Tx, sucursalID uuid.UUID, tipo string) (int64, error) {
	n, err := sqlcgen.New(tx).SumarContador(ctx, sqlcgen.SumarContadorParams{NegocioID: a.NegocioID, SucursalID: sucursalID, Tipo: tipo})
	if err != nil {
		return 0, fmt.Errorf("numerar el documento: %w", err)
	}
	return n, nil
}

// Comprobante escribe un número como se imprime: 0001-00000318.
func Comprobante(sucursal int32, numero int64) string {
	return fmt.Sprintf("%04d-%08d", sucursal, numero)
}

// hashDe resume un pedido ya interpretado, no su texto: así no importan los
// espacios ni el orden de los campos.
//
// Incluye quién lo manda. Si no, un encargado podría repetir la compra del dueño
// probando costos, hasta que uno le conteste que coincide.
func hashDe(a Actor, pedido any) ([]byte, error) {
	texto, err := json.Marshal(struct {
		Usuario uuid.UUID
		Pedido  any
	}{a.UsuarioID, pedido})
	if err != nil {
		return nil, fmt.Errorf("resumir el pedido: %w", err)
	}
	h := sha256.Sum256(texto)
	return h[:], nil
}
