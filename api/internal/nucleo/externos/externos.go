// Package externos trae cada día lo que no pasa dentro de Grizz: la cotización
// del dólar y la inflación. Es una tarea aparte, no parte de la API (ADR-0018).
package externos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/externos/sqlcgen"
)

// Tarea busca los datos y los guarda.
type Tarea struct {
	BaseDatosURL string // con el rol app_datos
	Cliente      *http.Client
}

// Nueva arma la tarea. Una fuente que no contesta no la puede dejar colgada.
func Nueva(baseDatosURL string) *Tarea {
	return &Tarea{BaseDatosURL: baseDatosURL, Cliente: &http.Client{Timeout: 10 * time.Second}}
}

// Correr trae todo una vez. Lo que falla no frena al resto: se guarda lo que se
// pudo y al final se devuelven los errores juntos, para que alguien se entere.
func (t *Tarea) Correr(ctx context.Context) error {
	conexion, err := pgx.Connect(ctx, t.BaseDatosURL)
	if err != nil {
		return fmt.Errorf("conectar a la base: %w", err)
	}
	defer func() { _ = conexion.Close(ctx) }()

	q := sqlcgen.New(conexion)
	return errors.Join(t.dolar(ctx, q, "oficial"), t.dolar(ctx, q, "blue"), t.ipc(ctx, q))
}

// Eventos atiende la invocación diaria en AWS: Lambda Web Adapter la convierte en
// un POST /events (ADR-0018).
func (t *Tarea) Eventos() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /events", func(w http.ResponseWriter, r *http.Request) {
		if err := t.Correr(r.Context()); err != nil {
			slog.ErrorContext(r.Context(), "datos externos: la tarea terminó con error", "error", err)
			// Un 500 avisa que hay que reintentarla (ADR-0027).
			http.Error(w, "la tarea terminó con error", http.StatusInternalServerError)
			return
		}
		// La alarma CotizacionOk busca este texto en el log: si se cambia acá, se
		// cambia en infra/prod/alarmas.tf (ADR-0017).
		slog.InfoContext(r.Context(), "datos externos: al día")
		_, _ = io.WriteString(w, "ok")
	})
	return mux
}

// tamanoMaximo sobra para el historial completo de cualquiera de las fuentes.
const tamanoMaximo = 10 << 20

// traer pide una URL y pasa el JSON de la respuesta a destino.
func (t *Tarea) traer(ctx context.Context, url string, destino any) error {
	pedido, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	r, err := t.Cliente.Do(pedido)
	if err != nil {
		return err // ya dice la URL
	}
	defer func() { _ = r.Body.Close() }()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("%s respondió %s", url, r.Status)
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, tamanoMaximo)).Decode(destino); err != nil {
		return fmt.Errorf("leer la respuesta de %s: %w", url, err)
	}
	return nil
}

// saltoMaximo separa un aumento fuerte de un error de la fuente, como un punto
// corrido. El 13/12/2023 el oficial se multiplicó por 2,2 en un día.
var saltoMaximo = decimal.NewFromInt(5)

// salta dice si un valor está demasiado lejos del anterior. Sin anterior, no hay
// con qué comparar.
func salta(anterior, valor decimal.Decimal) bool {
	return anterior.IsPositive() &&
		(valor.GreaterThan(anterior.Mul(saltoMaximo)) || valor.Mul(saltoMaximo).LessThan(anterior))
}
