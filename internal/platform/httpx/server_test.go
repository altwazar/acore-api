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

// TestServeRealServer is a smoke test against a real HTTP server: a listener on a free
// port, a live request, a correct shutdown when ctx is cancelled and the port released.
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
		require.NoError(t, err, "a clean shutdown must not return an error")
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop after the context was cancelled")
	}

	// the port is released: we can bind it again
	rebind, err := net.Listen("tcp", addr)
	require.NoError(t, err)
	require.NoError(t, rebind.Close())
}

func TestServeReturnsListenError(t *testing.T) {
	srv := NewServer("127.0.0.1:0", newTestRouter())

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, ln.Close()) // the listener is already closed — Serve must return an error

	err = Serve(context.Background(), ln, srv, quietLogger())
	require.Error(t, err)
	require.ErrorContains(t, err, "http server")
}
