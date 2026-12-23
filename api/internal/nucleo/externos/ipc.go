package externos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/GabrielGIR/Grizz/api/internal/nucleo/externos/sqlcgen"
)

// urlIPC es el IPC nacional, nivel general, del INDEC. Sin limit, la API manda
// los 100 meses más viejos: faltarían justo los últimos.
const urlIPC = "https://apis.datos.gob.ar/series/api/series?ids=148.3_INIVELNAL_DICI_M_26&format=json&limit=1000"

// indice es el de un mes. La API lo manda como un par: ["2026-10-01", 1234.5].
type indice struct {
	Mes   types.Date
	Valor *decimal.Decimal // nil si la serie tiene el mes pero no el dato
}

func (i *indice) UnmarshalJSON(crudo []byte) error {
	par := []any{&i.Mes, &i.Valor} // cada elemento se lee en su campo
	if err := json.Unmarshal(crudo, &par); err != nil {
		return err
	}
	if len(par) != 2 {
		return errors.New("cada mes tiene que ser un par de fecha y valor")
	}
	return nil
}

// ipc guarda los meses que falten. El INDEC publica cada uno a mediados del
// siguiente, así que casi siempre no hay nada nuevo (RN-21).
func (t *Tarea) ipc(ctx context.Context, q *sqlcgen.Queries) error {
	var r struct {
		Data []indice `json:"data"`
	}
	if err := t.traer(ctx, urlIPC, &r); err != nil {
		return fmt.Errorf("IPC: %w", err)
	}
	var p sqlcgen.GuardarIndicesParams
	anterior := decimal.Zero
	for _, i := range r.Data {
		if i.Valor == nil {
			continue
		}
		// Si un mes está mal, cambió algo de la serie: no se guarda ninguno.
		if i.Mes.Day() != 1 || !i.Valor.IsPositive() || salta(anterior, *i.Valor) {
			return fmt.Errorf("IPC: el índice del %s no puede ser %s (el anterior es %s)", i.Mes, i.Valor, anterior)
		}
		p.Meses = append(p.Meses, i.Mes.Time)
		p.Indices = append(p.Indices, *i.Valor)
		anterior = *i.Valor
	}
	if len(p.Meses) == 0 {
		return errors.New("IPC: la serie vino vacía")
	}
	nuevos, err := q.GuardarIndices(ctx, p)
	if err != nil {
		return fmt.Errorf("IPC: guardar: %w", err)
	}
	slog.InfoContext(ctx, "datos externos: IPC al día", "nuevos", nuevos)
	return nil
}
