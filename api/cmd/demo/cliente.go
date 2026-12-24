package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
)

// persona es alguien que entró a Grizz. Con negocio puesto, trabaja en él.
type persona struct {
	api     string
	token   string
	negocio uuid.UUID
}

// entrar consigue un token de la API local, que no pide contraseña.
func entrar(ctx context.Context, api, email, nombre string) (persona, error) {
	var r struct{ Token string }
	p := persona{api: api}
	err := p.pedir(ctx, "POST", "/local/token", map[string]string{"email": email, "nombre": nombre}, &r)
	if err != nil {
		return p, fmt.Errorf("entrar como %s (¿está corriendo la API local?): %w", nombre, err)
	}
	p.token = r.Token
	return p, nil
}

func (p persona) en(negocio uuid.UUID) persona {
	p.negocio = negocio
	return p
}

// pedir manda un pedido y lee la respuesta. Cualquier respuesta que no sea 2xx es
// un error, con lo que haya dicho la API.
func (p persona) pedir(ctx context.Context, metodo, ruta string, cuerpo, respuesta any) error {
	var cuerpoJSON bytes.Buffer
	if cuerpo != nil {
		if err := json.NewEncoder(&cuerpoJSON).Encode(cuerpo); err != nil {
			return fmt.Errorf("%s %s: armar el pedido: %w", metodo, ruta, err)
		}
	}
	r, err := http.NewRequestWithContext(ctx, metodo, p.api+ruta, &cuerpoJSON)
	if err != nil {
		return fmt.Errorf("%s %s: %w", metodo, ruta, err)
	}
	if cuerpo != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if p.token != "" {
		r.Header.Set("Authorization", "Bearer "+p.token)
	}
	if p.negocio != uuid.Nil {
		r.Header.Set("X-Negocio-Id", p.negocio.String())
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return fmt.Errorf("%s %s: %w", metodo, ruta, err)
	}
	defer func() { _ = res.Body.Close() }()
	datos, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("%s %s: leer la respuesta: %w", metodo, ruta, err)
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %d %s", metodo, ruta, res.StatusCode, datos)
	}
	if respuesta == nil {
		return nil
	}
	if err := json.Unmarshal(datos, respuesta); err != nil {
		return fmt.Errorf("%s %s: entender la respuesta: %w", metodo, ruta, err)
	}
	return nil
}
