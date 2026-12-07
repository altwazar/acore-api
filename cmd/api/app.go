package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"

	gendb "acore-api/db/gen/characters"
	gendbguilds "acore-api/db/gen/guilds"
	"acore-api/internal/catalogapi"
	"acore-api/internal/characters"
	"acore-api/internal/config"
	"acore-api/internal/guilds"
	"acore-api/internal/platform/db"
	"acore-api/internal/platform/httpx"
)

// schemaGuardTimeout bounds the check that the five azerothcore schemas exist. The check
// reads information_schema only, so it is quick; the limit is there for a server that
// answers slowly.
const schemaGuardTimeout = 10 * time.Second

// description is the DESCRIPTION section of the --help output. The usage line, the
// version and the flag list are rendered by urfave/cli itself.
const description = `acore-api — REST API поверх баз WotLK-сервера на AzerothCore.

Данные читаются из схем acore_auth, acore_characters, acore_playerbots, acore_world
и справочной базы aowow: персонажи, квесты, предметы, гильдии, команды арены,
достижения. Авторизация ещё не включена — API открыт.

Текущее состояние (этап 6): настройки HTTP-сервера и доступа к базе, служебные GET /healthz
и GET /readyz, проверка доступности базы и её пяти схем на старте, список персонажей
GET /api/v1/characters с пагинацией, фильтрами (guildId, guildName, race, class, gender,
isBot), сортировкой и локалью, справочники для фронта GET /api/v1/catalog/races,
/catalog/classes и /catalog/genders — словари рас, классов и полов, и GET
/api/v1/catalog/guilds — полный список гильдий {id, name} для автодополнения фронта.

Примеры:
  cp .env.example .env                    # адрес слушания и доступ к базе
  make testdb                             # тест-БД MySQL 8.4 в podman на 127.0.0.1:3307
  make run                                # go run ./cmd/api с настройками из .env
  api --host 0.0.0.0 --port 8080          # вывод наружу, например из-под podman
  curl http://127.0.0.1:8080/readyz       # проверка, что сервис и база живы
  curl 'http://127.0.0.1:8080/api/v1/characters?perPage=5&sort=level&order=desc'
  curl 'http://127.0.0.1:8080/api/v1/catalog/races'          # справочник рас с фракциями
  curl 'http://127.0.0.1:8080/api/v1/catalog/guilds'         # гильдии {id, name} для автодополнения

Настройки читаются из .env и переменных окружения; приоритет у флага командной строки:
флаг > переменная окружения > .env > значение по умолчанию.

Переменные окружения (и ключи .env):
  API_HOST        IP или хостнейм для слушания (по умолчанию 127.0.0.1)
  API_PORT        TCP-порт (по умолчанию 8080)
  API_LOG_FORMAT  формат логов: text или json (по умолчанию text)
  API_DEV         true — отладочные логи gin и debug-уровень (по умолчанию false)
  API_DEFAULT_LOCALE локаль по умолчанию для ?locale= (по умолчанию enUS)
  DB_HOST         адрес MySQL-сервера azerothcore (обязательно)
  DB_PORT         порт MySQL (по умолчанию 3306)
  DB_USER         пользователь базы (обязательно)
  DB_PASSWORD     пароль пользователя — только окружение или .env, флага нет`

// newApp describes the command line: flags, help text and the action that starts the
// server. stdout and stderr are injected so that tests can read the --help output.
func newApp(version string, stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:        "api",
		Usage:       "REST API поверх баз WotLK-сервера на AzerothCore",
		UsageText:   "api [options]",
		Description: description,
		Version:     version,
		Writer:      stdout,
		ErrWriter:   stderr,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "host",
				Usage:       "IP или хостнейм для слушания (переменная API_HOST)",
				DefaultText: config.DefaultHost,
			},
			&cli.IntFlag{
				Name:        "port",
				Usage:       "TCP-порт (переменная API_PORT)",
				DefaultText: fmt.Sprint(config.DefaultPort),
			},
			&cli.StringFlag{
				Name:  "env-file",
				Usage: "путь до файла .env",
				Value: config.DefaultEnvFile,
			},
			&cli.StringFlag{
				Name:  "db-host",
				Usage: "адрес MySQL-сервера azerothcore (переменная DB_HOST)",
			},
			&cli.IntFlag{
				Name:        "db-port",
				Usage:       "порт MySQL (переменная DB_PORT)",
				DefaultText: fmt.Sprint(config.DefaultDBPort),
			},
			&cli.StringFlag{
				Name:  "db-user",
				Usage: "пользователь базы (переменная DB_USER)",
			},
		},
		Action: serve,
	}
}

// serve reads the settings, builds the HTTP engine and accepts connections until the
// process is asked to stop by SIGINT or SIGTERM.
func serve(ctx context.Context, cmd *cli.Command) error {
	cfg, err := config.Resolve(cmd.String("env-file"), cmd.IsSet("env-file"), config.Overrides{
		Host:   cmd.String("host"),
		Port:   cmd.Int("port"),
		DBHost: cmd.String("db-host"),
		DBPort: cmd.Int("db-port"),
		DBUser: cmd.String("db-user"),
	})
	if err != nil {
		return err
	}

	logger := httpx.NewLogger(cfg.LogFormat, cfg.Dev)
	slog.SetDefault(logger)

	// The database is checked before the port opens: a process that cannot read anything
	// should not look healthy to a load balancer.
	start := time.Now()
	database, err := db.Open(ctx, cfg.DB.DSN(), cfg.DB.Addr())
	if err != nil {
		return fmt.Errorf("%w\n  Локальная тест-БД поднимается командой make testdb", err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.Error("закрываю пул MySQL", slog.String("адрес", database.Addr()), slog.Any("ошибка", err))
		}
	}()

	schemaCtx, cancelSchemas := context.WithTimeout(ctx, schemaGuardTimeout)
	defer cancelSchemas()
	// The error already names the missing schemas and how to get a local database.
	if err := database.EnsureSchemas(schemaCtx); err != nil {
		return err
	}

	logger.Info("база доступна",
		slog.String("addr", database.Addr()),
		slog.String("schemas", strings.Join(db.Schemas, ",")),
		slog.Duration("setup", time.Since(start)),
	)

	engine := httpx.NewRouter(httpx.Options{Logger: logger, Dev: cfg.Dev})
	httpx.RegisterHealth(engine)
	httpx.RegisterReady(engine, database, logger)

	characters.NewHandler(
		characters.NewService(characters.NewSQLCRepository(gendb.New(database.Pool()))),
		cfg.DefaultLocale,
		logger,
	).Register(engine)

	// The guild directory reads the guild table, so it is a feature package with
	// a repository, not a static dictionary; it just lives under /catalog.
	guilds.NewHandler(
		guilds.NewService(guilds.NewSQLCRepository(gendbguilds.New(database.Pool()))),
		cfg.DefaultLocale,
		logger,
	).Register(engine)

	// The reference dictionaries are static Go data from internal/catalog, no
	// database access, so the handler carries only the default locale.
	catalogapi.NewHandler(catalogapi.NewService(), cfg.DefaultLocale).Register(engine)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	ln, err := net.Listen("tcp", cfg.Addr())
	if err != nil {
		return fmt.Errorf("слушаю %s: %w", cfg.Addr(), err)
	}
	defer ln.Close()

	logger.Info("http слушает",
		slog.String("addr", ln.Addr().String()),
		slog.String("version", cmd.Version),
		slog.String("log", string(cfg.LogFormat)),
		slog.Bool("dev", cfg.Dev),
	)
	return httpx.Serve(ctx, ln, httpx.NewServer(cfg.Addr(), engine), logger)
}
