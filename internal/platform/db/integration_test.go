package db

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Integration tests need the local test database: make testdb starts MySQL 8.4 in podman
// with the five schemas. Without TEST_DB_HOST the tests are skipped, so make test stays
// independent of a running container. The Makefile target test-integration sets
// TEST_DB_HOST, TEST_DB_PORT, TEST_DB_USER and TEST_DB_PASSWORD.

// testDBConfig reads the TEST_DB_* settings.
func testDBConfig(t *testing.T) (dsn, addr string) {
	t.Helper()

	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		t.Skip("TEST_DB_HOST is not set — the integration tests need make testdb")
	}
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "3307"
	}
	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "acore"
	}
	password := os.Getenv("TEST_DB_PASSWORD")

	addr = fmt.Sprintf("%s:%s", host, port)
	return fmt.Sprintf("%s:%s@tcp(%s)/?charset=utf8mb4&parseTime=true&timeout=5s&readTimeout=15s",
		user, password, addr), addr
}

func TestIntegrationOpenPingAndSchemas(t *testing.T) {
	t.Parallel()

	dsn, addr := testDBConfig(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	d, err := Open(ctx, dsn, addr)
	require.NoError(t, err, "the MySQL of make testdb must answer")
	defer func() { require.NoError(t, d.Close()) }()

	require.Equal(t, addr, d.Addr())
	require.NoError(t, d.EnsureSchemas(ctx), "the test database must hold all five schemas")

	latency, err := d.Ready(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, latency, time.Duration(0))
	require.Less(t, latency, 5*time.Second)

	// One pool for all five schemas: every schema is reachable without reconfiguring
	// the connection, which is what the feature queries rely on.
	for _, schema := range Schemas {
		var tables int
		q := "SELECT count(*) FROM information_schema.tables WHERE table_schema = ?"
		require.NoError(t, d.Pool().QueryRowContext(ctx, q, schema).Scan(&tables))
		require.GreaterOrEqual(t, tables, 0, "schema %s must be reachable through the same pool", schema)
	}

	// The pool settings from Open are in effect.
	require.Equal(t, maxOpenConns, d.Pool().Stats().MaxOpenConnections)
}
