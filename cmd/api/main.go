// Command api — REST API поверх баз WotLK-сервера на AzerothCore.
//
// Источник данных — схемы acore_auth, acore_characters, acore_playerbots, acore_world
// и справочная база aowow. На этапе 1 реализованы конфигурация, HTTP-сервер и служебный
// GET /healthz; остальные маршруты добавляются по этапам плана.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"acore-api/internal/config"
	"acore-api/internal/platform/httpx"
)

// version подставляется при сборке (make build, -ldflags -X main.version=...);
// при go run остаётся dev.
var version = "dev"

// description — верхняя часть вывода --help.
const description = `acore-api — REST API поверх баз WotLK-сервера на AzerothCore.

Данные читаются из схем acore_auth, acore_characters, acore_playerbots, acore_world
и справочной базы aowow: персонажи, квесты, предметы, гильдии, команды арены,
достижения. Авторизация ещё не включена — API открыт.

Текущее состояние (этап 1): настройки, HTTP-сервер и служебный GET /healthz.

Использование:
  api [--host IP] [--port PORT] [--env-file ФАЙЛ] [--version] [--help]

Примеры:
  cp .env.example .env                    # адрес и порт слушания
  make run                                # go run ./cmd/api с настройками из .env
  api --host 0.0.0.0 --port 8080          # вывод наружу, например из-под podman
  curl http://127.0.0.1:8080/healthz      # проверка, что сервис отвечает

Настройки читаются из .env и переменных окружения; приоритет у флага командной строки:
флаг > переменная окружения > .env > значение по умолчанию.

Переменные окружения (и ключи .env):
  API_HOST        IP или хостнейм для слушания (по умолчанию 127.0.0.1)
  API_PORT        TCP-порт (по умолчанию 8080)
  API_LOG_FORMAT  формат логов: text или json (по умолчанию text)
  API_DEV         true — отладочные логи gin и debug-уровень (по умолчанию false)

Переменные подключения к БД (DB_HOST, DB_PORT, DB_USER, DB_PASSWORD) появятся вместе
со следующим этапом, когда в коде появится слой db и проверка наличия пяти схем.
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

// run — точка входа, вынесенная ради тестов вывода --help и разбора флагов.
func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("api", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		host        = fs.String("host", "", "IP или хостнейм для слушания (см. также API_HOST)")
		port        = fs.Int("port", 0, "TCP-порт (см. также API_PORT)")
		envFile     = fs.String("env-file", config.DefaultEnvFile, "путь до файла .env")
		showVersion = fs.Bool("version", false, "показать версию и выйти")
	)

	// Текст помощи — на stdout, сообщения об ошибках разбора — на stderr.
	printUsage := func(w io.Writer) {
		fs.SetOutput(w)
		fmt.Fprint(w, description)
		fmt.Fprintln(w, "Флаги:")
		fs.PrintDefaults()
		fs.SetOutput(stderr)
	}
	fs.Usage = func() { printUsage(stdout) }

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil // помощь уже напечатана
		}
		return fmt.Errorf("разбираю аргументы: %w", err)
	}

	// fs.Visit обходит только те флаги, которые действительно задали.
	envFileSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "env-file" {
			envFileSet = true
		}
	})

	if *showVersion {
		fmt.Fprintf(stdout, "acore-api %s\n", version)
		return nil
	}

	cfg, err := config.Resolve(*envFile, envFileSet, config.Overrides{
		Host: *host,
		Port: *port,
	})
	if err != nil {
		return err
	}

	logger := httpx.NewLogger(cfg.LogFormat, cfg.Dev)
	slog.SetDefault(logger)

	engine := httpx.NewRouter(httpx.Options{Logger: logger, Dev: cfg.Dev})
	httpx.RegisterHealth(engine)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ln, err := net.Listen("tcp", cfg.Addr())
	if err != nil {
		return fmt.Errorf("слушаю %s: %w", cfg.Addr(), err)
	}
	defer ln.Close()

	logger.Info("http слушает",
		slog.String("addr", ln.Addr().String()),
		slog.String("version", version),
		slog.String("log", string(cfg.LogFormat)),
		slog.Bool("dev", cfg.Dev),
	)
	return httpx.Serve(ctx, ln, httpx.NewServer(cfg.Addr(), engine), logger)
}
