package httpx

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// newTestRouter builds an engine with the health route and a quiet logger.
func newTestRouter() *gin.Engine {
	r := NewRouter(Options{Logger: quietLogger()})
	RegisterHealth(r)
	return r
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func get(r *gin.Engine, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

// decodeJSON reads a response body as JSON.
func decodeJSON(w *httptest.ResponseRecorder, target any) error {
	return json.Unmarshal(w.Body.Bytes(), target)
}

func TestHealthzSucceeds(t *testing.T) {
	w := get(newTestRouter(), HealthPath)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	require.JSONEq(t, `{"status":"ok"}`, w.Body.String())
}

func TestHealthzUnknownMethodAndPath(t *testing.T) {
	r := newTestRouter()

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, HealthPath, nil))
	require.Equal(t, http.StatusMethodNotAllowed, w.Code, "a service route only accepts GET")

	require.Equal(t, http.StatusNotFound, get(r, "/nope").Code)
	require.Equal(t, http.StatusNotFound, get(r, "/health").Code, "there is no other spelling of health")
}

func TestHealthzDoesNotRequireTrailingSlash(t *testing.T) {
	// RedirectTrailingSlash is on by default in gin: /healthz/ -> 301 to /healthz.
	w := get(newTestRouter(), HealthPath+"/")
	require.Equal(t, http.StatusMovedPermanently, w.Code)
	require.Equal(t, HealthPath, w.Header().Get("Location"))
}

func TestRecoveredPanicReturns500(t *testing.T) {
	r := NewRouter(Options{Logger: quietLogger()})
	r.GET("/boom", func(*gin.Context) { panic("recovery check") })

	w := get(r, "/boom")
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
