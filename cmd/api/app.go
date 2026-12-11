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
const description = `acore-api — a REST API over the databases of an AzerothCore WotLK server.

Data comes from the acore_auth, acore_characters, acore_playerbots and acore_world
schemas plus the aowow reference database: characters, quests, items, guilds, arena
teams, achievements. Endpoints answer to a Bearer token: POST /api/v1/auth/token hands
one out for the login and password of a game account from acore_auth (the password is
checked by recomputing the SRP6 verifier, the database stores no passwords), every other
route needs an Authorization: Bearer <token> header. The service probes, the reference
directories and the login route itself are open.

Current state (stage 10): the HTTP, database and authorization settings, the GET /healthz
and GET /readyz probes, a startup check of the database and its five schemas, the login
route and GET /api/v1/auth/me, character lists with pagination, filters, sorting and
locale, the character card with its guild, achievements, arena, skills and talents, the
character's equipment and talents, and the /api/v1/catalog/* directories. The endpoint by
endpoint list is README.md and openapi.yaml.

Examples:
  cp .env.example .env                    # listen address, database access, token key
  make testdb                             # MySQL 8.4 test database in podman on 127.0.0.1:3307
  make run                                # go run ./cmd/api with the settings from .env
  api --host 0.0.0.0 --port 8080          # expose the API, for example from inside podman
  curl http://127.0.0.1:8080/readyz       # check that the service and the database are alive
  curl -X POST http://127.0.0.1:8080/api/v1/auth/token \
       -H 'Content-Type: application/json' -d '{"username":"TESTUSER","password":"passuser"}'
  TOKEN=$(...)                            # the token from the answer of the previous request
  curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:8080/api/v1/auth/me
  curl 'http://127.0.0.1:8080/api/v1/characters?perPage=5&sort=level&order=desc'
  curl 'http://127.0.0.1:8080/api/v1/catalog/races'          # races with their factions
  curl 'http://127.0.0.1:8080/api/v1/catalog/guilds'         # guilds {id, name} for autocompletion

Settings are read from .env and the environment, and a command line flag wins:
flag > environment variable > .env > default value.

Environment variables (and the .env keys):
  API_HOST        IP or hostname to listen on (default 127.0.0.1)
  API_PORT        TCP port (default 8080)
  API_LOG_FORMAT  log format: text or json (default text)
  API_DEV         true — gin debug logs and the debug level (default false)
  API_DEFAULT_LOCALE default locale for ?locale= (default enUS)
  API_TRUSTED_PROXIES addresses or networks whose X-Forwarded-For is trusted (default empty)
  API_AUTH_ENABLED false — the API is open, no authorization is needed (default true)
  API_AUTH_SECRET token signing key, at least 32 bytes — environment or .env only
  API_AUTH_TOKEN_TTL token lifetime (default 1h, a token cannot be revoked)
  API_AUTH_ISSUER issuer written into the token (default acore-api)
  API_AUTH_REALM_ID which realm's access level we count, -1 = every realm (default -1)
  API_AUTH_LOGIN_RATE login rate as "limit-period" (default 10-M)
  DB_HOST         address of the azerothcore MySQL server (required)
  DB_PORT         MySQL port (default 3306)
  DB_USER         database user (required)
  DB_PASSWORD     user password — environment or .env only, there is no flag`

// newApp describes the command line: flags, help text and the action that starts the
// server. stdout and stderr are injected so that tests can read the --help output.
func newApp(version string, stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:        "api",
		Usage:       "REST API over the databases of an AzerothCore WotLK server",
		UsageText:   "api [options]",
		Description: description,
		Version:     version,
		Writer:      stdout,
		ErrWriter:   stderr,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "host",
				Usage:       "IP or hostname to listen on (API_HOST)",
				DefaultText: config.DefaultHost,
			},
			&cli.IntFlag{
				Name:        "port",
				Usage:       "TCP port (API_PORT)",
				DefaultText: fmt.Sprint(config.DefaultPort),
			},
			&cli.StringFlag{
				Name:  "env-file",
				Usage: "path to the .env file",
				Value: config.DefaultEnvFile,
			},
			&cli.StringFlag{
				Name:  "db-host",
				Usage: "address of the azerothcore MySQL server (DB_HOST)",
			},
			&cli.IntFlag{
				Name:        "db-port",
				Usage:       "MySQL port (DB_PORT)",
				DefaultText: fmt.Sprint(config.DefaultDBPort),
			},
			&cli.StringFlag{
				Name:  "db-user",
				Usage: "database user (DB_USER)",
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
		return fmt.Errorf("%w\n  The local test database is started by make testdb", err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.Error("closing the MySQL pool", slog.String("addr", database.Addr()), slog.Any("error", err))
		}
	}()

	schemaCtx, cancelSchemas := context.WithTimeout(ctx, schemaGuardTimeout)
	defer cancelSchemas()
	// The error already names the missing schemas and how to get a local database.
	if err := database.EnsureSchemas(schemaCtx); err != nil {
		return err
	}

	logger.Info("database ready",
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
			return fmt.Errorf("%w\n  The key goes in .env as API_AUTH_SECRET; generate one with openssl rand -base64 32", err)
		}
		logger.Warn("authorization is off and there is no signing key — the login route is not mounted, the endpoints are open")
		tokens = nil
	}

	// The middleware goes on the engine before any route is mounted: gin fixes the handler
	// chain of a route when the route is registered, so middleware added later would protect
	// nothing.
	if cfg.Auth.Enabled {
		engine.Use(auth.RequireAuth(tokens, publicRoutes(), logger))
	} else {
		logger.Warn("authorization is off (API_AUTH_ENABLED=false) — every endpoint answers without a token")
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
		return fmt.Errorf("listening on %s: %w", cfg.Addr(), err)
	}
	defer ln.Close()

	logger.Info("http listening",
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
