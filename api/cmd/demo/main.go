// Comando demo: llena la base local con un comercio de ejemplo, "Repuestos La
// Curva", con cinco meses de ventas, compras y gastos.
//
// Carga todo por la API, como lo haría la app: si algo del recorrido se rompe,
// acá se ve. Lo único que hace por atrás es lo que nadie puede hacer desde la
// app: correr las fechas hacia el pasado, activar el plan y cargar un dólar y una
// inflación inventados. Por eso solo funciona contra esta compu.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GabrielGIR/Grizz/api/internal/plataforma/config"
)

func main() {
	urlAPI := flag.String("api", "http://localhost:8080", "dónde está la API")
	flag.Parse()
	if err := correr(context.Background(), *urlAPI, config.URLAdmin(os.Getenv)); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func correr(ctx context.Context, urlAPI, urlBase string) error {
	for _, u := range []string{urlAPI, urlBase} {
		if err := exigirLocal(u); err != nil {
			return err
		}
	}
	bd, err := pgxpool.New(ctx, urlBase)
	if err != nil {
		return fmt.Errorf("abrir la base: %w", err)
	}
	defer bd.Close()

	d := &demo{api: urlAPI, bd: bd, ahora: time.Now()}
	return d.cargar(ctx)
}

// exigirLocal rechaza cualquier dirección que no sea esta compu: los datos son
// inventados y no tienen que terminar nunca en una base de verdad.
func exigirLocal(direccion string) error {
	u, err := url.Parse(direccion)
	if err != nil {
		return errors.New("la dirección de la API o de la base está mal escrita")
	}
	if !slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname()) {
		return fmt.Errorf("demo solo carga datos en esta compu, y %q es otra", u.Hostname())
	}
	return nil
}
