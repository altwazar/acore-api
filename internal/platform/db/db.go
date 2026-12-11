// Package db owns the connection to the MySQL server of an azerothcore instance.
//
// There is one pool for the whole application: the five schemas (acore_auth,
// acore_characters, acore_playerbots, acore_world and aowow) live on the same server, so
// the DSN has no database name and every query names the schema itself. The package also
// checks that the schemas exist - the azerothcore server has them, a random MySQL does
// not - and provides the check used by the readiness endpoint.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// Schemas are the canonical azerothcore schema names. They are not configuration: the
// server is installed with these names, so a connection without them is the wrong server.
// aowow is the reference database with localized names of spells, talents and items.
// Treat the slice as read only.
var Schemas = []string{
	"acore_auth",
	"acore_characters",
	"acore_playerbots",
	"acore_world",
	"aowow",
}

// Pool limits. The API is read only and runs behind a limiter, so a small pool is
// enough; connections are recycled so that a MySQL restart does not leave stale ones.
const (
	maxOpenConns    = 10
	maxIdleConns    = 5
	connMaxLifetime = 15 * time.Minute
)

// DefaultPingTimeout bounds a readiness check when the caller has no deadline of its
// own; the driver's connect timeout in the DSN does not cover a server that accepts TCP
// but answers slowly.
const DefaultPingTimeout = 3 * time.Second

// DB is a connection pool plus the checks the application needs before it serves data.
type DB struct {
	pool *sql.DB
	addr string // host:port for logs and errors; the DSN and its password stay inside
	q    querier
}

// sqlRows and querier are the reading part of *sql.DB. Splitting it out lets the schema
// check be tested with a fake answer instead of a real server.
type sqlRows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (sqlRows, error)
}

// poolQuerier adapts *sql.DB to querier.
type poolQuerier struct{ pool *sql.DB }

func (p poolQuerier) QueryContext(ctx context.Context, query string, args ...any) (sqlRows, error) {
	return p.pool.QueryContext(ctx, query, args...)
}

// Open creates the pool and makes sure the server answers: a database that is down or
// unreachable must stop the process instead of returning empty answers. The dsn is built
// by the config package, addr is only host:port.
func Open(ctx context.Context, dsn, addr string) (*DB, error) {
	pool, err := sql.Open("mysql", dsn)
	if err != nil {
		// The DSN comes from our own config, so this only happens on a malformed
		// value; the driver error may quote the DSN, which is why it is not wrapped.
		return nil, fmt.Errorf("creating the MySQL connection pool %s", addr)
	}
	pool.SetMaxOpenConns(maxOpenConns)
	pool.SetMaxIdleConns(maxIdleConns)
	pool.SetConnMaxLifetime(connMaxLifetime)

	d := &DB{pool: pool, addr: addr, q: poolQuerier{pool: pool}}
	if err := d.Ping(ctx); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("MySQL %s is not reachable: %w", addr, err)
	}
	return d, nil
}

// Pool gives feature packages access to the shared pool. Queries must name the schema
// (acore_characters.characters) because the connection has no default database.
func (d *DB) Pool() *sql.DB { return d.pool }

// Addr is host:port without credentials.
func (d *DB) Addr() string { return d.addr }

// Ping checks that at least one connection to the server works.
func (d *DB) Ping(ctx context.Context) error {
	return d.pool.PingContext(ctx)
}

// Ready pings the server and reports how long it took: the readiness endpoint shows the
// latency and logs it. The check is bounded by DefaultPingTimeout when ctx has no
// deadline, so a hanging server cannot hold the endpoint open.
func (d *DB) Ready(ctx context.Context) (time.Duration, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultPingTimeout)
		defer cancel()
	}

	start := time.Now()
	if err := d.Ping(ctx); err != nil {
		return time.Since(start), err
	}
	return time.Since(start), nil
}

// Close releases the pool.
func (d *DB) Close() error {
	return d.pool.Close()
}

// EnsureSchemas checks that the server has all five azerothcore schemas. A missing one
// means the connection points at the wrong server or the database was not installed, so
// the process must not start.
func (d *DB) EnsureSchemas(ctx context.Context) error {
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(Schemas)), ", ")
	query := "SELECT schema_name FROM information_schema.schemata WHERE schema_name IN (" + placeholders + ")"

	rows, err := d.q.QueryContext(ctx, query, schemaArgs()...)
	if err != nil {
		return fmt.Errorf("reading the schema list of MySQL %s: %w", d.addr, err)
	}
	defer rows.Close()

	var found []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("reading the schema list of MySQL %s: %w", d.addr, err)
		}
		found = append(found, name)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("reading the schema list of MySQL %s: %w", d.addr, err)
	}

	if missing := missingSchemas(Schemas, found); len(missing) > 0 {
		return &MissingSchemasError{Addr: d.addr, Missing: missing}
	}
	return nil
}

// schemaArgs are the query arguments for the IN list.
func schemaArgs() []any {
	args := make([]any, len(Schemas))
	for i, name := range Schemas {
		args[i] = name
	}
	return args
}

// missingSchemas returns the required schemas the server does not report, keeping the
// order of required.
func missingSchemas(required, found []string) []string {
	present := make(map[string]struct{}, len(found))
	for _, name := range found {
		present[name] = struct{}{}
	}

	var missing []string
	for _, name := range required {
		if _, ok := present[name]; !ok {
			missing = append(missing, name)
		}
	}
	return missing
}

// MissingSchemasError lists the schemas the server is missing.
type MissingSchemasError struct {
	Addr    string
	Missing []string
}

func (e *MissingSchemasError) Error() string {
	return fmt.Sprintf(
		"MySQL %s has no schemas %s — an azerothcore server with the databases %s is required (local test database: make testdb)",
		e.Addr, strings.Join(e.Missing, ", "), strings.Join(Schemas, ", "),
	)
}
