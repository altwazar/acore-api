package httpx

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

// Options — настройки создаваемого движка.
type Options struct {
	Logger *slog.Logger
	Dev    bool // подробные логи gin и debug-уровень
}

// NewRouter создаёт движок gin без стандартного логгера: access-лог и паники
// пишутся в slog. Режим разработки включает отладочные сообщения gin о маршрутах.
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
	// 405 вместо 404, когда путь известен, но метод другой.
	engine.HandleMethodNotAllowed = true
	// Доверять X-Forwarded-For пока некому: список прокси (API_TRUSTED_PROXIES) появится
	// вместе с лимитером по IP. Пока заголовок клиента не влияет на ClientIP.
	if err := engine.SetTrustedProxies(nil); err != nil {
		logger.Error("настраиваю доверенные прокси", slog.Any("ошибка", err))
	}

	engine.Use(RequestLog(logger), RecoverToLog(logger))
	return engine
}

// RequestLog пишет каждый запрос: метод, путь, совпавший маршрут, статус и длительность.
// Служебные маршруты уходят в debug, чтобы liveness-пробы не засоряли лог.
func RequestLog(l *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		level := slog.LevelInfo
		if c.FullPath() == HealthPath {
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

// RecoverToLog перехватывает панику обработчика: пишет в лог саму панику и стек,
// клиенту — 500. Тело ошибки в формате problem+json появится вместе с остальными
// ошибками API, сейчас у паники только голый статус.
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
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	}
}
