package analisis

import (
	"fmt"
	"time"

	"github.com/GabrielGIR/Grizz/api/internal/contrato"
	"github.com/GabrielGIR/Grizz/api/internal/nucleo/acceso"
)

// En este paquete un mes es su día 1, como medianoche UTC: la misma forma en la
// que pgx lee y escribe una columna date.

const formatoMes = "2006-01"

// leerMes interpreta el mes pedido. Sin él, es el que está en curso en el negocio.
func leerMes(a acceso.Actor, pedido *contrato.Mes) (time.Time, error) {
	if pedido == nil {
		return mesDe(a.Hoy()), nil
	}
	mes, err := time.Parse(formatoMes, *pedido)
	if err != nil {
		return time.Time{}, fmt.Errorf("leer el mes: %w", err)
	}
	return mes, nil
}

func mesDe(fecha time.Time) time.Time { return fecha.AddDate(0, 0, 1-fecha.Day()) }

func nombreDelMes(mes time.Time) contrato.Mes { return mes.Format(formatoMes) }
