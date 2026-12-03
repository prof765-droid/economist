package httpapi

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// Главное свойство корректной остановки: запрос, начатый до сигнала,
// дорабатывает и получает ответ, а Serve возвращается только после него.
func TestServeFinishesInFlightRequestOnShutdown(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "done")
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- serve(ctx, NewServer(ln.Addr().String(), handler), ln)
	}()

	type result struct {
		body string
		err  error
	}
	respCh := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			respCh <- result{err: err}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		respCh <- result{body: string(body), err: err}
	}()

	<-entered
	cancel()

	select {
	case err := <-serveErr:
		t.Fatalf("Serve вернулся до окончания запроса: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)

	if r := <-respCh; r.err != nil || r.body != "done" {
		t.Fatalf("ответ = %q, ошибка = %v", r.body, r.err)
	}
	if err := <-serveErr; err != nil {
		t.Fatalf("Serve() = %v, want nil", err)
	}
}

func TestServeFailsWhenAddressIsBusy(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()

	err = Serve(context.Background(), NewServer(busy.Addr().String(), http.NotFoundHandler()))

	if err == nil {
		t.Fatal("Serve() = nil, want error")
	}
}
