package httpx

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

// Options configures the engine being created.
type Options struct {
	Logger *slog.Logger
	Dev    bool // verbose gin logs and debug level
}

// NewRouter creates a gin engine without the standard logger: the access log and
// panics go to slog. Development mode enables gin's debug messages about the routes.
func NewRouter(o Options) *gin.Engine {
	logger := o.Logger
	if logger == nil {
		logger = slog.Default()
	}

	if o.Dev {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	// 405 instead of 404 when the path is known but the method differs.
	engine.HandleMethodNotAllowed = true
	// Unknown paths and methods answer in the same format as the API errors of the
	// handlers, so a client parses one kind of body for every failure.
	engine.NoRoute(func(c *gin.Context) { AbortProblem(c, http.StatusNotFound, "", "Такого маршрута нет") })
	engine.NoMethod(func(c *gin.Context) {
		AbortProblem(c, http.StatusMethodNotAllowed, "", fmt.Sprintf("Метод %s для этого маршрута не поддерживается", c.Request.Method))
	})
	// There is nobody to trust X-Forwarded-For yet: the proxy list (API_TRUSTED_PROXIES)
	// comes together with the per-IP limiter. For now the client header cannot affect ClientIP.
	if err := engine.SetTrustedProxies(nil); err != nil {
		logger.Error("настраиваю доверенные прокси", slog.Any("ошибка", err))
	}

	engine.Use(RequestLog(logger), RecoverToLog(logger))
	return engine
}

// RequestLog writes every request: method, path, matched route, status and duration.
// Service routes go to debug so that liveness and readiness probes do not pollute the
// log; a failing readiness check still logs a warning of its own.
func RequestLog(l *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		level := slog.LevelInfo
		if route := c.FullPath(); route == HealthPath || route == ReadyPath {
			level = slog.LevelDebug
		}

		l.Log(c.Request.Context(), level, "http",
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.String("route", c.FullPath()),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("dur", time.Since(start)),
		)
	}
}

// RecoverToLog catches a handler panic: it logs the panic and its stack, the client gets
// a 500 in problem+json without internal details.
func RecoverToLog(l *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				l.Error("паника в обработчике",
					slog.String("method", c.Request.Method),
					slog.String("path", c.Request.URL.Path),
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)
				AbortProblem(c, http.StatusInternalServerError, "", "Внутренняя ошибка сервиса")
			}
		}()
		c.Next()
	}
}
