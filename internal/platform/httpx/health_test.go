package httpx

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// newTestRouter собирает движок с health-маршрутом и тихим логгером.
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
	require.Equal(t, http.StatusMethodNotAllowed, w.Code, "метод у служебного маршрута только GET")

	require.Equal(t, http.StatusNotFound, get(r, "/nope").Code)
	require.Equal(t, http.StatusNotFound, get(r, "/health").Code, "другого написания health не существует")
}

func TestHealthzDoesNotRequireTrailingSlash(t *testing.T) {
	// RedirectTrailingSlash по умолчанию в gin: /healthz/ -> 301 на /healthz.
	w := get(newTestRouter(), HealthPath+"/")
	require.Equal(t, http.StatusMovedPermanently, w.Code)
	require.Equal(t, HealthPath, w.Header().Get("Location"))
}

func TestRecoveredPanicReturns500(t *testing.T) {
	r := NewRouter(Options{Logger: quietLogger()})
	r.GET("/boom", func(*gin.Context) { panic("проверка recovery") })

	w := get(r, "/boom")
	require.Equal(t, http.StatusInternalServerError, w.Code)
}
