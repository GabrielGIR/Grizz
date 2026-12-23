package administracion

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"time"
)

// esperaSMTP es lo máximo que puede tardar un envío.
const esperaSMTP = 30 * time.Second

// Email es un mensaje de texto, sin formato.
type Email struct {
	Para   string
	Asunto string
	Cuerpo string
}

// EnviarPorSMTP arma el envío con las variables de entorno. SES habla SMTP, así
// que no hace falta el SDK de AWS (ADR-0029). Devuelve nil si no hay servidor.
func EnviarPorSMTP(variable func(string) string) (Enviar, error) {
	servidor := variable("SMTP_SERVIDOR")
	if servidor == "" {
		return nil, nil
	}
	host, _, err := net.SplitHostPort(servidor)
	if err != nil {
		return nil, fmt.Errorf("SMTP_SERVIDOR va con el puerto, como email-smtp.sa-east-1.amazonaws.com:587: %w", err)
	}
	remitente, err := mail.ParseAddress(variable("EMAIL_REMITENTE"))
	if err != nil {
		return nil, fmt.Errorf("EMAIL_REMITENTE tiene que ser un email: %w", err)
	}
	usuario, clave := variable("SMTP_USUARIO"), variable("SMTP_CLAVE")
	if (usuario == "") != (clave == "") {
		return nil, errors.New("SMTP_USUARIO y SMTP_CLAVE van juntas: falta una")
	}

	return func(ctx context.Context, e Email) error {
		texto, err := armar(remitente, e, time.Now())
		if err != nil {
			return err
		}
		// smtp.SendMail hace lo mismo, pero sin límite de tiempo: un servidor que no
		// contesta dejaría el comando colgado, con el negocio bloqueado.
		con, err := (&net.Dialer{Timeout: esperaSMTP}).DialContext(ctx, "tcp", servidor)
		if err != nil {
			return fmt.Errorf("conectarse a SMTP: %w", err)
		}
		defer func() { _ = con.Close() }()
		if err := con.SetDeadline(time.Now().Add(esperaSMTP)); err != nil {
			return err
		}
		c, err := smtp.NewClient(con, host)
		if err != nil {
			return fmt.Errorf("saludar al servidor SMTP: %w", err)
		}
		if hay, _ := c.Extension("STARTTLS"); hay {
			if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
				return fmt.Errorf("cifrar la conexión: %w", err)
			}
		}
		if usuario != "" {
			// PlainAuth se niega a mandar la clave si la conexión no está cifrada.
			if err := c.Auth(smtp.PlainAuth("", usuario, clave, host)); err != nil {
				return fmt.Errorf("entrar al servidor SMTP: %w", err)
			}
		}
		if err := c.Mail(remitente.Address); err != nil {
			return fmt.Errorf("remitente rechazado: %w", err)
		}
		if err := c.Rcpt(e.Para); err != nil {
			return fmt.Errorf("destinatario rechazado: %w", err)
		}
		w, err := c.Data()
		if err != nil {
			return fmt.Errorf("mandar el mensaje: %w", err)
		}
		if _, err := w.Write(texto); err != nil {
			return fmt.Errorf("mandar el mensaje: %w", err)
		}
		if err := w.Close(); err != nil { // recién acá el servidor lo acepta
			return fmt.Errorf("mandar el mensaje: %w", err)
		}
		// El mensaje ya salió: si falla la despedida, no es un error de envío.
		_ = c.Quit()
		return nil
	}, nil
}

// armar escribe el mensaje como viaja. Las cabeceras son una por línea: un nombre
// de negocio con un salto de línea podría agregar una propia, como otro
// destinatario. Codificar el asunto lo impide, y de paso cuida los acentos.
func armar(de *mail.Address, e Email, cuando time.Time) ([]byte, error) {
	para, err := mail.ParseAddress(e.Para)
	if err != nil {
		return nil, fmt.Errorf("el email del destinatario no es válido: %w", err)
	}
	var m bytes.Buffer
	for _, c := range [][2]string{
		{"From", de.String()},
		{"To", para.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", e.Asunto)},
		{"Date", cuando.Format(time.RFC1123Z)},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		fmt.Fprintf(&m, "%s: %s\r\n", c[0], c[1])
	}
	m.WriteString("\r\n")
	cuerpo := quotedprintable.NewWriter(&m)
	if _, err := cuerpo.Write([]byte(e.Cuerpo)); err != nil {
		return nil, err
	}
	if err := cuerpo.Close(); err != nil {
		return nil, err
	}
	return m.Bytes(), nil
}
