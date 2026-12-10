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

	gendbauth "github.com/altwazar/acore-api/db/gen/auth"
	gendb "github.com/altwazar/acore-api/db/gen/characters"
	gendbequipment "github.com/altwazar/acore-api/db/gen/equipment"
	gendbguilds "github.com/altwazar/acore-api/db/gen/guilds"
	gendbtalents "github.com/altwazar/acore-api/db/gen/talents"
	gendbtalenttrees "github.com/altwazar/acore-api/db/gen/talenttrees"
	"github.com/altwazar/acore-api/internal/auth"
	"github.com/altwazar/acore-api/internal/catalogapi"
	"github.com/altwazar/acore-api/internal/characters"
	"github.com/altwazar/acore-api/internal/config"
	"github.com/altwazar/acore-api/internal/equipment"
	"github.com/altwazar/acore-api/internal/guilds"
	"github.com/altwazar/acore-api/internal/platform/db"
	"github.com/altwazar/acore-api/internal/platform/httpx"
	"github.com/altwazar/acore-api/internal/talents"
	"github.com/altwazar/acore-api/internal/talenttrees"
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
достижения. Доступ к эндпоинтам — по Bearer-токену: POST /api/v1/auth/token выдаёт его по
логину и паролю игрового аккаунта из acore_auth (пароль проверяется пересчётом SRP6-хеша,
в базе паролей нет), остальное требует заголовок Authorization: Bearer <token>. Служебные
маршруты, справочники и сам вход открыты.

Текущее состояние (этап 10): настройки HTTP-сервера, доступа к базе и авторизации, служебные
GET /healthz и GET /readyz, проверка доступности базы и её пяти схем на старте, вход
POST /api/v1/auth/token и GET /api/v1/auth/me, список персонажей GET /api/v1/characters с
пагинацией, фильтрами (guildId, guildName, race, class, gender, isBot), сортировкой и
локалью, карточки персонажа GET /api/v1/characters/{id} и /api/v1/characters/by-name/{name}
с гильдией, достижениями, ареной, навыками и талантами, снаряжение персонажа
GET /api/v1/characters/{id}/equipment и /api/v1/characters/by-name/{name}/equipment —
надетые предметы с именем (по локали), иконкой, качеством, характеристиками, уроном,
сокетами, зачарованием и сетом, таланты персонажа GET /api/v1/characters/{id}/talents и
/api/v1/characters/by-name/{name}/talents — обе сборки с очками, активной сборкой и
взятыми талантами по веткам, справочники для фронта
GET /api/v1/catalog/races, /catalog/classes и /catalog/genders — словари рас, классов и
полов, GET /api/v1/catalog/equipment-slots и /catalog/inventory-types — словари слотов
экипировки и типов инвентаря, GET /api/v1/catalog/guilds — полный список гильдий {id, name}
для автодополнения, и GET /api/v1/catalog/talent-trees — полные деревья талантов класса
(узлы, позиции, требования, тексты ранков) для калькулятора.

Примеры:
  cp .env.example .env                    # адрес слушания, доступ к базе и ключ токенов
  make testdb                             # тест-БД MySQL 8.4 в podman на 127.0.0.1:3307
  make run                                # go run ./cmd/api с настройками из .env
  api --host 0.0.0.0 --port 8080          # вывод наружу, например из-под podman
  curl http://127.0.0.1:8080/readyz       # проверка, что сервис и база живы
  curl -X POST http://127.0.0.1:8080/api/v1/auth/token \
       -H 'Content-Type: application/json' -d '{"username":"TESTUSER","password":"passuser"}'
  TOKEN=$(...)                            # token из ответа предыдущего запроса
  curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:8080/api/v1/auth/me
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
  API_TRUSTED_PROXIES адреса или сети, чьему X-Forwarded-For верим (по умолчанию пусто)
  API_AUTH_ENABLED false — API открыт, авторизация не требуется (по умолчанию true)
  API_AUTH_SECRET ключ подписи токенов, не короче 32 байт — только окружение или .env
  API_AUTH_TOKEN_TTL время жизни токена (по умолчанию 1h, отозвать токен нельзя)
  API_AUTH_ISSUER издатель в токене (по умолчанию acore-api)
  API_AUTH_REALM_ID реал, чей уровень доступа учитываем, -1 = все реали (по умолчанию -1)
  API_AUTH_LOGIN_RATE норма входа вида «лимит-период» (по умолчанию 10-M)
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

// publicRoutes are the routes that answer without a token: the two probes, the login route
// that hands the token out, and everything under /api/v1/catalog — the reference dictionaries
// of internal/catalog (catalogapi.PathRaces, PathClasses, PathGenders, PathEquipmentSlots,
// PathInventoryTypes) and the guild directory (guilds.Path). The catalog half is deliberate:
// the front needs races, classes and guild names to build the character list's filters
// before anyone has logged in, and none of those lists says anything about a particular
// player.
//
// The list is an allowlist: a route that is not named here is protected, so a new endpoint
// cannot be published open by mistake.
func publicRoutes() auth.PublicRoutes {
	const catalogPrefix = "/api/v1/catalog/"
	return auth.PublicRoutes{
		Paths:    []string{httpx.HealthPath, httpx.ReadyPath, auth.TokenPath},
		Prefixes: []string{catalogPrefix},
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

	engine := httpx.NewRouter(httpx.Options{
		Logger:         logger,
		Dev:            cfg.Dev,
		TrustedProxies: cfg.TrustedProxies,
	})

	// The token layer is built before the port opens: a process that cannot sign tokens
	// should not start serving half of its contract. With authorization off the key is
	// optional — without it the login route is not mounted at all and the API stays open.
	tokens, err := auth.NewTokens(cfg.Auth.Secret, cfg.Auth.Issuer, cfg.Auth.TokenTTL)
	if err != nil {
		if cfg.Auth.Enabled {
			return fmt.Errorf("%w\n  Ключ задаётся в .env: API_AUTH_SECRET, сгенерировать — openssl rand -base64 32", err)
		}
		logger.Warn("авторизация выключена и ключа подписи нет — вход не смонтирован, эндпоинты открыты")
		tokens = nil
	}

	// The middleware goes on the engine before any route is mounted: gin fixes the handler
	// chain of a route when the route is registered, so middleware added later would protect
	// nothing.
	if cfg.Auth.Enabled {
		engine.Use(auth.RequireAuth(tokens, publicRoutes(), logger))
	} else {
		logger.Warn("авторизация выключена (API_AUTH_ENABLED=false) — все эндпоинты отвечают без токена")
	}

	httpx.RegisterHealth(engine)
	httpx.RegisterReady(engine, database, logger)

	if tokens != nil {
		limiter, err := auth.NewLoginLimiter(cfg.Auth.LoginRate)
		if err != nil {
			return err
		}
		auth.NewHandler(
			auth.NewService(auth.NewSQLCRepository(gendbauth.New(database.Pool())), tokens, cfg.Auth.RealmID, logger),
			limiter,
			logger,
		).Register(engine)
	}

	characters.NewHandler(
		characters.NewService(characters.NewSQLCRepository(gendb.New(database.Pool()))),
		cfg.DefaultLocale,
		logger,
	).Register(engine)

	// Equipment reads the worn area of one character; its routes hang off the
	// characters path and share its path parameters.
	equipment.NewHandler(
		equipment.NewService(equipment.NewSQLCRepository(gendbequipment.New(database.Pool()))),
		cfg.DefaultLocale,
		logger,
	).Register(engine)

	// Talents reads the learned talents of one character against the aowow rank
	// reference; its routes hang off the characters path like equipment's.
	talents.NewHandler(
		talents.NewService(talents.NewSQLCRepository(gendbtalents.New(database.Pool()))),
		cfg.DefaultLocale,
		logger,
	).Register(engine)

	// The talent tree catalog reads the aowow reference (dbc_talent and friends),
	// so it is a feature package with a repository; it just lives under /catalog.
	talenttrees.NewHandler(
		talenttrees.NewService(talenttrees.NewSQLCRepository(gendbtalenttrees.New(database.Pool()))),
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
		slog.Bool("auth", cfg.Auth.Enabled),
		slog.Duration("tokenTTL", cfg.Auth.TokenTTL),
		slog.String("loginRate", cfg.Auth.LoginRate),
	)
	return httpx.Serve(ctx, ln, httpx.NewServer(cfg.Addr(), engine), logger)
}
