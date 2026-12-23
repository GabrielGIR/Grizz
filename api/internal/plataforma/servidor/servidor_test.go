package servidor

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// Al apagar, un request en curso termina y recibe su respuesta.
func TestAtenderEsperaLosRequestsEnCurso(t *testing.T) {
	empezo := make(chan struct{})
	seguir := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(empezo)
		<-seguir
		io.WriteString(w, "listo")
	})}

	l, err := net.Listen("tcp", "127.0.0.1:0") // 0: el sistema elige un puerto libre
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()

	apagado := make(chan error, 1)
	go func() { apagado <- atender(ctx, srv, l) }()

	respuesta := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + l.Addr().String())
		if err != nil {
			respuesta <- "error: " + err.Error()
			return
		}
		defer resp.Body.Close()
		cuerpo, _ := io.ReadAll(resp.Body)
		respuesta <- string(cuerpo)
	}()

	<-empezo
	cancelar()
	select {
	case err := <-apagado:
		t.Fatalf("se apagó con un request en curso (error: %v)", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(seguir)
	if got := <-respuesta; got != "listo" {
		t.Errorf("respuesta = %q, se esperaba %q", got, "listo")
	}
	if err := <-apagado; err != nil {
		t.Errorf("el apagado dio error: %v", err)
	}
}
