package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ReadyPath is the readiness endpoint. Unlike GET /healthz it checks the dependencies:
// the answer says whether the API can actually read data right now.
const ReadyPath = "/readyz"

// ReadyTimeout bounds the dependency check: a probe must not wait long, and a MySQL that
// accepts TCP but answers slowly must not hold the request open. The db layer bounds a
// context without a deadline as well - this is the outer boundary.
const ReadyTimeout = 3 * time.Second

// ReadyChecker is the dependency of the readiness endpoint: it reports whether the data
// source answers and how long that took. The db package implements it.
type ReadyChecker interface {
	Ready(ctx context.Context) (time.Duration, error)
}

// RegisterReady adds GET /readyz. The response is short like /healthz and is an
// exception to the {"data":..., "meta":...} envelope; a failure is 503 in
// application/problem+json. chk must not be nil - the caller wires it from the db pool.
func RegisterReady(r gin.IRoutes, chk ReadyChecker, l *slog.Logger) {
	if l == nil {
		l = slog.Default()
	}

	r.GET(ReadyPath, func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), ReadyTimeout)
		defer cancel()

		latency, err := chk.Ready(ctx)
		if err != nil {
			// The driver error may name hosts and database users, so the client only
			// sees a generic answer while the details go to the log.
			l.Warn("readiness: the database is not reachable",
				slog.String("error", err.Error()),
				slog.Duration("check", latency),
			)
			AbortProblem(c, http.StatusServiceUnavailable, "", "The database is unavailable, the service is not ready")
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"db":     gin.H{"ok": true, "latencyMs": latency.Milliseconds()},
		})
	})
}
