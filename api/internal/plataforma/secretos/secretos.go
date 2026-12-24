// Package secretos trae de AWS lo que no puede estar en la configuración de la
// Lambda: las conexiones a la base (ADR-0011).
package secretos

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// sufijo convierte el nombre de una variable en el de la que dice dónde está su
// valor: BASE_DATOS_URL_SSM=/grizz/prod/base-datos-api.
const sufijo = "_SSM"

// espera es lo máximo que se le da a AWS. Sin límite, un corte de SSM dejaría a
// la Lambda arrancando hasta que la maten, sin decir por qué.
const espera = 5 * time.Second

// Agregar devuelve la misma función que lee las variables, pero que también sabe
// las que están guardadas en SSM Parameter Store. Fuera de AWS no hay ninguna, y
// no se conecta a ningún lado.
func Agregar(ctx context.Context, variable func(string) string, nombres ...string) (func(string) string, error) {
	return agregar(ctx, variable, "", nombres)
}

func agregar(ctx context.Context, variable func(string) string, servidor string, nombres []string) (func(string) string, error) {
	valores := map[string]string{}
	ctx, cancelar := context.WithTimeout(ctx, espera)
	defer cancelar()

	for _, nombre := range nombres {
		parametro := variable(nombre + sufijo)
		if parametro == "" {
			continue
		}
		r, err := cliente(variable, servidor).GetParameter(ctx, &ssm.GetParameterInput{
			Name:           aws.String(parametro),
			WithDecryption: aws.Bool(true),
		})
		if err != nil {
			return nil, fmt.Errorf("leer %s de SSM: %w", parametro, err)
		}
		valores[nombre] = aws.ToString(r.Parameter.Value)
	}

	return func(nombre string) string {
		if v, ok := valores[nombre]; ok {
			return v
		}
		return variable(nombre)
	}, nil
}

// cliente se arma con lo que Lambda deja en las variables de entorno. El módulo
// de configuración del SDK hace lo mismo, pero trae media docena de formas más
// de buscar credenciales que acá no se usan.
func cliente(variable func(string) string, servidor string) *ssm.Client {
	opciones := ssm.Options{
		Region: variable("AWS_REGION"),
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{
				AccessKeyID:     variable("AWS_ACCESS_KEY_ID"),
				SecretAccessKey: variable("AWS_SECRET_ACCESS_KEY"),
				SessionToken:    variable("AWS_SESSION_TOKEN"),
			}, nil
		}),
	}
	if servidor != "" { // en los tests
		opciones.BaseEndpoint = aws.String(servidor)
	}
	return ssm.New(opciones)
}
