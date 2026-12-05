package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// shutdownTimeout меньше 10 секунд, которые Docker ждёт после SIGTERM
// перед SIGKILL: иначе Docker убьёт процесс посреди остановки.
const shutdownTimeout = 5 * time.Second

// NewServer задаёт таймауты явно: у http.Server по умолчанию их нет, и медленный
// клиент держит соединение сколько угодно (атака Slowloris).
func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// Serve работает, пока не отменён ctx, затем останавливает сервер: новые
// соединения не принимаются, начатые запросы дорабатывают до shutdownTimeout.
// Порт занимаем до запуска горутины, чтобы ошибка «адрес занят» вернулась
// сразу, а не потерялась в горутине.
func Serve(ctx context.Context, srv *http.Server) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", srv.Addr, err)
	}

	return serve(ctx, srv, ln)
}

func serve(ctx context.Context, srv *http.Server, ln net.Listener) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		// Serve вернулся сам, без Shutdown: это всегда сбой.
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// Отдельный контекст: ctx уже отменён, с ним Shutdown завершился бы сразу,
	// не дождавшись начатых запросов.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	// После Shutdown горутина получает http.ErrServerClosed — это штатный исход.
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
