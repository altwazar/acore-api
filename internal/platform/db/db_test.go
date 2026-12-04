package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fakeRows is a stand in for *sql.Rows: the rows are given as slices of columns.
type fakeRows struct {
	rows   [][]string
	pos    int
	closed int
	err    error // error reported by Close
}

func (f *fakeRows) Next() bool { return f.pos < len(f.rows) }

func (f *fakeRows) Scan(dest ...any) error {
	if len(dest) != 1 {
		return errors.New("fakeRows: one column expected")
	}
	*(dest[0].(*string)) = f.rows[f.pos][0]
	f.pos++
	return nil
}

func (f *fakeRows) Close() error {
	f.closed++
	return f.err
}

// fakeQuerier answers one query and records what was asked.
type fakeQuerier struct {
	rows  *fakeRows
	err   error
	query string
	args  []any
}

func (f *fakeQuerier) QueryContext(_ context.Context, query string, args ...any) (sqlRows, error) {
	f.query = query
	f.args = args
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

// newFakeDB returns a DB whose reading part is fake; the pool is not used by these tests.
func newFakeDB(addr string, q querier) *DB {
	return &DB{addr: addr, q: q}
}

func TestMissingSchemas(t *testing.T) {
	required := []string{"a", "b", "c"}

	for _, tc := range []struct {
		name  string
		found []string
		want  []string
	}{
		{"all present", []string{"a", "b", "c"}, nil},
		{"extra schemas are fine", []string{"c", "a", "b", "other"}, nil},
		{"one missing", []string{"a", "c"}, []string{"b"}},
		{"order follows required", []string{"c", "a"}, []string{"b"}},
		{"nothing found", nil, required},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, missingSchemas(required, tc.found))
		})
	}
}

func TestEnsureSchemas(t *testing.T) {
	fq := &fakeQuerier{rows: &fakeRows{rows: [][]string{
		{"acore_world"}, {"aowow"}, {"acore_auth"}, {"acore_characters"}, {"acore_playerbots"},
	}}}
	d := newFakeDB("127.0.0.1:3307", fq)

	require.NoError(t, d.EnsureSchemas(context.Background()))

	require.Contains(t, fq.query, "information_schema.schemata")
	require.Equal(t, strings.Count(fq.query, "?"), len(Schemas), "every schema is a bound argument")
	require.Equal(t, strings.Join(Schemas, ","), strings.Join(toStrings(fq.args), ","),
		"the query asks exactly for the canonical schemas")
}

func TestEnsureSchemasReportsMissing(t *testing.T) {
	fq := &fakeQuerier{rows: &fakeRows{rows: [][]string{
		{"acore_world"}, {"acore_auth"}, {"acore_characters"}, {"aowow"},
	}}}
	d := newFakeDB("127.0.0.1:3307", fq)

	err := d.EnsureSchemas(context.Background())
	require.Error(t, err)

	var missing *MissingSchemasError
	require.ErrorAs(t, err, &missing)
	require.Equal(t, []string{"acore_playerbots"}, missing.Missing)

	require.Contains(t, err.Error(), "127.0.0.1:3307")
	require.Contains(t, err.Error(), "acore_playerbots")
	require.Contains(t, err.Error(), "make testdb", "the error must say how to get a local database")
}

func TestEnsureSchemasQueryError(t *testing.T) {
	fq := &fakeQuerier{err: errors.New("access denied")}
	d := newFakeDB("db.internal:3306", fq)

	err := d.EnsureSchemas(context.Background())
	require.ErrorContains(t, err, "db.internal:3306")
	require.ErrorContains(t, err, "access denied")
}

func TestEnsureSchemasCloseError(t *testing.T) {
	fq := &fakeQuerier{rows: &fakeRows{
		rows: [][]string{{"acore_world"}, {"acore_auth"}, {"acore_characters"}, {"acore_playerbots"}, {"aowow"}},
		err:  errors.New("network"),
	}}
	d := newFakeDB("127.0.0.1:3307", fq)

	require.ErrorContains(t, d.EnsureSchemas(context.Background()), "network")
}

func TestEnsureSchemasCancelledContext(t *testing.T) {
	fq := &fakeQuerier{rows: &fakeRows{}, err: context.Canceled}
	d := newFakeDB("127.0.0.1:3307", fq)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, d.EnsureSchemas(ctx), context.Canceled)
}

func TestOpenUnreachableKeepsPasswordOut(t *testing.T) {
	// Port 1 on localhost refuses connections, so Open must fail before it returns a pool.
	_, err := Open(context.Background(), "api:sup3rsecret@tcp(127.0.0.1:1)/?timeout=1s", "127.0.0.1:1")

	require.Error(t, err)
	require.Contains(t, err.Error(), "127.0.0.1:1")
	require.NotContains(t, err.Error(), "sup3rsecret", "errors and logs must never carry the password")
	require.NotContains(t, err.Error(), "api:sup3rsecret")
}

func TestOpenCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Open(ctx, "api:pass@tcp(127.0.0.1:1)/", "127.0.0.1:1")
	require.Error(t, err)
	require.ErrorIs(t, err, context.Canceled)
}

func TestReadyFailsOnClosedPool(t *testing.T) {
	// sql.Open does not connect, so this works without a server; the pool is then closed
	// and Ready must report the failure instead of panicking.
	pool, err := newClosedPool()
	require.NoError(t, err)

	d := &DB{pool: pool, addr: "127.0.0.1:3307", q: poolQuerier{pool: pool}}
	latency, err := d.Ready(context.Background())
	require.Error(t, err)
	require.GreaterOrEqual(t, latency, time.Duration(0))
	require.Equal(t, "127.0.0.1:3307", d.Addr())
}

func TestReadyHonoursCallerDeadline(t *testing.T) {
	pool, err := newClosedPool()
	require.NoError(t, err)
	d := &DB{pool: pool, addr: "127.0.0.1:3307", q: poolQuerier{pool: pool}}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err = d.Ready(ctx)
	require.Error(t, err)
	require.Less(t, time.Since(start), 2*time.Second, "a dead pool must not be retried for long")
}

// newClosedPool builds a closed mysql pool. sql.Open does not connect, so no server is
// needed to get a pool that is already released.
func newClosedPool() (*sql.DB, error) {
	pool, err := sql.Open("mysql", "api:pass@tcp(127.0.0.1:1)/?timeout=100ms")
	if err != nil {
		return nil, err
	}
	return pool, pool.Close()
}

func toStrings(args []any) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = a.(string)
	}
	return out
}
