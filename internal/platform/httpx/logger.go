// Package httpx — HTTP-слой приложения: движок gin, логирующие middleware,
// служебные маршруты и запуск/остановка сервера.
//
// Общий envelope {"data":..., "meta":...} и ошибки problem+json появятся вместе с
// первыми бизнес-endpoint-ами; на этапе 1 здесь только конфигурация сервера и /healthz.
package httpx

import (
	"log/slog"
	"os"

	"acore-api/internal/config"
)

// NewLogger строит логгер приложения: text для человека, json для Further-обработки.
// В режиме разработки включается debug-уровень.
func NewLogger(format config.LogFormat, dev bool) *slog.Logger {
	level := slog.LevelInfo
	if dev {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{Level: level}

	if format == config.LogJSON {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}
