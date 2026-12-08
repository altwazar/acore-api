package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// fakeReady stands in for the db pool: it returns a canned latency and error, and
// records the context it was given.
type fakeReady struct {
	latency time.Duration
	err     error

	// hang makes the check wait for the caller's deadline, like a MySQL that accepts
	// the connection but never answers.
	hang bool

	ctx   context.Context
	calls int
}

func (f *fakeReady) Ready(ctx context.Context) (time.Duration, error) {
	f.ctx = ctx
	f.calls++

	if f.hang {
		start := time.Now()
		<-ctx.Done()
		return time.Since(start), ctx.Err()
	}
	return f.latency, f.err
}

// newReadyRouter builds an engine with both service routes.
func newReadyRouter(chk ReadyChecker) *gin.Engine {
	r := NewRouter(Options{Logger: quietLogger()})
	RegisterHealth(r)
	RegisterReady(r, chk, quietLogger())
	return r
}

func TestReadyzReportsDatabaseLatency(t *testing.T) {
	chk := &fakeReady{latency: 12 * time.Millisecond}

	w := get(newReadyRouter(chk), ReadyPath)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	require.JSONEq(t, `{"status":"ok","db":{"ok":true,"latencyMs":12}}`, w.Body.String())
	require.Equal(t, 1, chk.calls, "readiness is checked on every request, not cached")
}

func TestReadyzUnavailableIsProblem(t *testing.T) {
	chk := &fakeReady{err: errors.New("dial tcp 10.0.0.5:3306: connect: connection refused for user acore")}

	w := get(newReadyRouter(chk), ReadyPath)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.Equal(t, ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

	var body Problem
	require.NoError(t, decodeJSON(w, &body))
	require.Equal(t, "about:blank", body.Type)
	require.Equal(t, "Service Unavailable", body.Title)
	require.Equal(t, http.StatusServiceUnavailable, body.Status)
	require.NotEmpty(t, body.Detail)
	require.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", body.Detail, "detail is the API client's language")
	require.Equal(t, ReadyPath, body.Instance)

	// The driver error names hosts and users: only the log sees it.
	require.NotContains(t, w.Body.String(), "10.0.0.5")
	require.NotContains(t, w.Body.String(), "acore")
}

func TestReadyzBoundsTheCheck(t *testing.T) {
	chk := &fakeReady{hang: true}

	// The checker never answers on its own, so only the deadline can end the request.
	// A short request deadline keeps the test fast; ReadyTimeout is checked through the
	// deadline the checker receives.
	reqCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	req := httptest.NewRequest(http.MethodGet, ReadyPath, nil).WithContext(reqCtx)
	w := httptest.NewRecorder()
	newReadyRouter(chk).ServeHTTP(w, req)

	require.Equal(t, http.StatusServiceUnavailable, w.Code)

	deadline, ok := chk.ctx.Deadline()
	require.True(t, ok, "the checker gets a context with a deadline")
	require.LessOrEqual(t, time.Until(deadline), ReadyTimeout)
}

func TestReadyzOnlyAcceptsGet(t *testing.T) {
	r := newReadyRouter(&fakeReady{})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, ReadyPath, nil))
	require.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestReadyzIsNotHealthz(t *testing.T) {
	// The two service routes stay separate: one answers without dependencies.
	r := newReadyRouter(&fakeReady{err: errors.New("down")})

	require.Equal(t, http.StatusOK, get(r, HealthPath).Code)
	require.Equal(t, http.StatusServiceUnavailable, get(r, ReadyPath).Code)
}
