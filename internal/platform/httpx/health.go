package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// HealthPath is the path of the service endpoint.
const HealthPath = "/healthz"

// RegisterHealth adds GET /healthz — the liveness check: the process answers,
// dependencies (the database) are not checked. The response is an exception to the
// common {"data":..., "meta":...} envelope: a service route has its own short format.
// Readiness with a ping of the five schemas comes with the db layer.
func RegisterHealth(r gin.IRoutes) {
	r.GET(HealthPath, func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
}
