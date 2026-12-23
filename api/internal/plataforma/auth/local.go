package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

// Para desarrollar sin Auth0, cada compu tiene su propia clave: con ella
// cmd/token-local firma tokens y la API los acepta. En AWS config no deja usarla.

const (
	emisorLocal    = "https://grizz.local/"
	audienciaLocal = "https://api.grizz.local"
)

// ClaveLocal lee la clave de esta compu y, si no existe, la crea.
func ClaveLocal(ruta string) (*rsa.PrivateKey, error) {
	contenido, err := os.ReadFile(ruta)
	if errors.Is(err, fs.ErrNotExist) {
		return crearClave(ruta)
	}
	if err != nil {
		return nil, fmt.Errorf("leer la clave local: %w", err)
	}

	bloque, _ := pem.Decode(contenido)
	if bloque == nil {
		return nil, fmt.Errorf("la clave local %s está dañada: borrala y se crea otra", ruta)
	}
	clave, err := x509.ParsePKCS1PrivateKey(bloque.Bytes)
	if err != nil {
		return nil, fmt.Errorf("la clave local %s está dañada: borrala y se crea otra: %w", ruta, err)
	}
	return clave, nil
}

func crearClave(ruta string) (*rsa.PrivateKey, error) {
	clave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generar la clave local: %w", err)
	}
	contenido := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(clave),
	})
	if err := os.MkdirAll(filepath.Dir(ruta), 0o700); err != nil {
		return nil, fmt.Errorf("guardar la clave local: %w", err)
	}
	if err := os.WriteFile(ruta, contenido, 0o600); err != nil {
		return nil, fmt.Errorf("guardar la clave local: %w", err)
	}
	return clave, nil
}

// FirmarLocal arma un token como los de Auth0, firmado con la clave local.
func FirmarLocal(clave *rsa.PrivateKey, i Identidad, duracion time.Duration) (string, error) {
	ahora := time.Now()
	token, err := jwt.NewBuilder().
		Issuer(emisorLocal).
		Audience([]string{audienciaLocal}).
		Subject(i.Sub).
		IssuedAt(ahora).
		Expiration(ahora.Add(duracion)).
		Claim("https://grizz/email", i.Email).
		Claim("https://grizz/nombre", i.Nombre).
		Build()
	if err != nil {
		return "", fmt.Errorf("armar el token: %w", err)
	}
	firmado, err := jwt.Sign(token, jwt.WithKey(jwa.RS256(), clave))
	if err != nil {
		return "", fmt.Errorf("firmar el token: %w", err)
	}
	return string(firmado), nil
}
