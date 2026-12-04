package httpx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Таймауты HTTP-сервера: защищают от медленных клиентов и висящих соединений.
const (
	ReadHeaderTimeout = 5 * time.Second
	ReadTimeout       = 15 * time.Second
	WriteTimeout      = 30 * time.Second
	IdleTimeout       = 90 * time.Second

	// ShutdownTimeout — сколько ждём завершения активных запросов при остановке.
	ShutdownTimeout = 10 * time.Second
)

// NewServer оборачивает обработчик в http.Server с таймаутами.
func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: ReadHeaderTimeout,
		ReadTimeout:       ReadTimeout,
		WriteTimeout:      WriteTimeout,
		IdleTimeout:       IdleTimeout,
	}
}

// Serve принимает соединения на ln, пока не завершится ctx: по сигналу сервер перестаёт
// принимать новые соединения и дожидается текущих (не дольше ShutdownTimeout).
//
// Listener создаёт вызывающий код: занятый порт виден сразу до readiness-лога,
// а тесты могут взять свободный порт (127.0.0.1:0).
func Serve(ctx context.Context, ln net.Listener, srv *http.Server, l *slog.Logger) error {
	if l == nil {
		l = slog.Default()
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http-сервер: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		l.Info("получен сигнал остановки, завершаю запросы")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("останавливаю http-сервер: %w", err)
	}
	return nil
}
