package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Routes that no handler serves must answer in the same problem+json format as the API
// errors, otherwise a client has to parse two kinds of failure.
func TestNotFoundIsProblem(t *testing.T) {
	w := get(newTestRouter(), "/characters/42")

	require.Equal(t, http.StatusNotFound, w.Code)
	require.Equal(t, ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

	var body Problem
	require.NoError(t, decodeJSON(w, &body))
	require.Equal(t, "Not Found", body.Title)
	require.Equal(t, "/characters/42", body.Instance)
	require.NotEmpty(t, body.Detail)
	require.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", body.Detail, "detail is the API client's language")
}

func TestMethodNotAllowedIsProblem(t *testing.T) {
	w := httptest.NewRecorder()
	newTestRouter().ServeHTTP(w, httptest.NewRequest(http.MethodDelete, HealthPath, nil))

	require.Equal(t, http.StatusMethodNotAllowed, w.Code)
	require.Equal(t, ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

	var body Problem
	require.NoError(t, decodeJSON(w, &body))
	require.Equal(t, "Method Not Allowed", body.Title)
	require.Contains(t, body.Detail, http.MethodDelete)
	require.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", body.Detail, "detail is the API client's language")
}

func TestRecoveredPanicIsProblem(t *testing.T) {
	r := NewRouter(Options{Logger: quietLogger()})
	r.GET("/boom", func(*gin.Context) { panic("recovery check") })

	w := get(r, "/boom")
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.Equal(t, ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

	var body Problem
	require.NoError(t, decodeJSON(w, &body))
	require.Equal(t, "Internal Server Error", body.Title)
	// The panic text and the stack stay in the log.
	require.NotContains(t, w.Body.String(), "recovery check")
}
