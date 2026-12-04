package httpx

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestServeRealServer — смоук-тест на настоящем HTTP-сервере: listener на свободном
// порту, живой запрос, корректная остановка по отмене ctx и освобождение порта.
func TestServeRealServer(t *testing.T) {
	engine := newTestRouter()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, ln, NewServer(addr, engine), quietLogger()) }()

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + addr + HealthPath)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.JSONEq(t, `{"status":"ok"}`, string(body))

	cancel()
	select {
	case err := <-done:
		require.NoError(t, err, "корректная остановка не должна давать ошибку")
	case <-time.After(5 * time.Second):
		t.Fatal("сервер не остановился после отмены контекста")
	}

	// порт освобождён: на него можно снова сесть
	rebind, err := net.Listen("tcp", addr)
	require.NoError(t, err)
	require.NoError(t, rebind.Close())
}

func TestServeReturnsListenError(t *testing.T) {
	srv := NewServer("127.0.0.1:0", newTestRouter())

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, ln.Close()) // listener уже закрыт — Serve должен вернуть ошибку

	err = Serve(context.Background(), ln, srv, quietLogger())
	require.Error(t, err)
	require.ErrorContains(t, err, "http-сервер")
}
