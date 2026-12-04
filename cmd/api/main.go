// Command api is a REST API over the databases of an AzerothCore WotLK server.
//
// Data comes from the acore_auth, acore_characters, acore_playerbots and acore_world
// schemas plus the reference aowow database. Stage 1 provides configuration, the HTTP
// server and the service GET /healthz; the remaining routes are added stage by stage.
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

// version is injected at build time (make build, -ldflags -X main.version=...);
// under go run it stays dev.
var version = "dev"

// description is the upper part of the --help output.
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

// run is the entry point, extracted so that --help output and flag parsing can be tested.
func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("api", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		host        = fs.String("host", "", "IP или хостнейм для слушания (см. также API_HOST)")
		port        = fs.Int("port", 0, "TCP-порт (см. также API_PORT)")
		envFile     = fs.String("env-file", config.DefaultEnvFile, "путь до файла .env")
		showVersion = fs.Bool("version", false, "показать версию и выйти")
	)

	// Help text goes to stdout, parse errors go to stderr.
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
			return nil // help has already been printed
		}
		return fmt.Errorf("разбираю аргументы: %w", err)
	}

	// fs.Visit only visits the flags that were actually set.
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
