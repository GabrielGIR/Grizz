package administracion_test

import (
	"bufio"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"

	"github.com/GabrielGIR/Grizz/api/internal/administracion"
)

// servidorSMTP contesta lo mínimo del protocolo y guarda lo que recibe. Rechaza al
// destinatario que empieza con "nadie".
func servidorSMTP(t *testing.T) (direccion string, comandos *[]string, mensaje *string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	comandos, mensaje = &[]string{}, new(string)
	termino := make(chan struct{})
	t.Cleanup(func() { _ = l.Close(); <-termino })
	go func() {
		defer close(termino)
		con, err := l.Accept()
		if err != nil {
			return
		}
		defer con.Close()
		decir := func(s string) { _, _ = io.WriteString(con, s+"\r\n") }
		decir("220 listo")
		lineas := bufio.NewScanner(con)
		for lineas.Scan() {
			c := lineas.Text()
			*comandos = append(*comandos, c)
			switch {
			case strings.HasPrefix(c, "EHLO"):
				decir("250-hola")
				decir("250 AUTH PLAIN")
			case strings.HasPrefix(c, "AUTH"):
				decir("235 pasá")
			case strings.HasPrefix(c, "RCPT TO:<nadie"):
				decir("550 no existe")
			case c == "DATA":
				decir("354 mandalo")
				for lineas.Scan() && lineas.Text() != "." {
					*mensaje += strings.TrimPrefix(lineas.Text(), ".") + "\r\n" // el protocolo duplica el punto inicial
				}
				decir("250 recibido")
			case c == "QUIT":
				decir("221 chau")
				return
			default:
				decir("250 bien")
			}
		}
	}()
	return l.Addr().String(), comandos, mensaje
}

func variables(m map[string]string) func(string) string { return func(v string) string { return m[v] } }

func TestEnviarPorSMTP(t *testing.T) {
	direccion, comandos, mensaje := servidorSMTP(t)
	enviar, err := administracion.EnviarPorSMTP(variables(map[string]string{
		"SMTP_SERVIDOR": direccion, "SMTP_USUARIO": "ana", "SMTP_CLAVE": "secreta", "EMAIL_REMITENTE": "Grizz <no-responder@grizz.example>",
	}))
	if err != nil {
		t.Fatal(err)
	}
	// Un nombre que intenta sumar una cabecera, y con acentos.
	asunto := "Se borran los datos de Ñandú\r\nBcc: otro@malo.example\r\n\r\nen Grizz, que es una línea bastante larga"
	cuerpo := "Hola:\n\n.una línea que empieza con punto\nAdiós, ñandú\n"
	if err := enviar(t.Context(), administracion.Email{Para: "ana@ejemplo.com", Asunto: asunto, Cuerpo: cuerpo}); err != nil {
		t.Fatal(err)
	}

	destinatarios := 0
	for _, c := range *comandos {
		if strings.HasPrefix(c, "RCPT") {
			destinatarios++
		}
	}
	if destinatarios != 1 {
		t.Errorf("tiene %d destinatarios: %q", destinatarios, *comandos)
	}
	m, err := mail.ReadMessage(strings.NewReader(*mensaje))
	if err != nil {
		t.Fatalf("el mensaje está mal armado: %v\n%s", err, *mensaje)
	}
	if m.Header.Get("Bcc") != "" || len(m.Header) != 7 {
		t.Errorf("se coló una cabecera: %v", m.Header)
	}
	if leido, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); err != nil || leido != asunto {
		t.Errorf("el asunto llega como %q, %v", leido, err)
	}
	if de, err := m.Header.AddressList("From"); err != nil || de[0].Address != "no-responder@grizz.example" {
		t.Errorf("remitente %v, %v", de, err)
	}
	texto, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ReplaceAll(string(texto), "\r\n", "\n"); got != cuerpo {
		t.Errorf("el cuerpo llega como %q", got)
	}
}

func TestEnviarPorSMTPRechazado(t *testing.T) {
	direccion, _, mensaje := servidorSMTP(t)
	enviar, err := administracion.EnviarPorSMTP(variables(map[string]string{
		"SMTP_SERVIDOR": direccion, "EMAIL_REMITENTE": "no-responder@grizz.example",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := enviar(t.Context(), administracion.Email{Para: "nadie@ejemplo.com"}); err == nil || *mensaje != "" {
		t.Errorf("error = %v, mensaje = %q", err, *mensaje)
	}
	if err := enviar(t.Context(), administracion.Email{Para: "a@ejemplo.com>\r\nRCPT TO:<otro@malo.example"}); err == nil {
		t.Error("aceptó un destinatario con dos direcciones")
	}
}

func TestConfiguracionSMTP(t *testing.T) {
	if enviar, err := administracion.EnviarPorSMTP(variables(nil)); enviar != nil || err != nil {
		t.Errorf("sin servidor: %v", err)
	}
	for nombre, m := range map[string]map[string]string{
		"sin puerto":    {"SMTP_SERVIDOR": "smtp.example", "EMAIL_REMITENTE": "a@b.example"},
		"sin remitente": {"SMTP_SERVIDOR": "smtp.example:587"},
		"sin la clave":  {"SMTP_SERVIDOR": "smtp.example:587", "EMAIL_REMITENTE": "a@b.example", "SMTP_USUARIO": "ana"},
	} {
		if _, err := administracion.EnviarPorSMTP(variables(m)); err == nil {
			t.Errorf("%s: no dio error", nombre)
		}
	}
}
