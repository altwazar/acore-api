package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// HealthPath — путь служебного endpoint-а.
const HealthPath = "/healthz"

// RegisterHealth добавляет GET /healthz — liveness-проверка: процесс отвечает,
// зависимости (БД) не проверяются. Ответ — исключение из общего envelope
// {"data":..., "meta":...}: у служебного маршрута свой короткий формат.
// Readiness с ping-ом пяти схем добавим вместе со слоем db.
func RegisterHealth(r gin.IRoutes) {
	r.GET(HealthPath, func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
}
