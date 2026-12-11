package guilds

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "github.com/altwazar/acore-api/db/gen/guilds"
)

// Integration tests run against the seeded test database (make testdb + make
// seed); without TEST_DB_HOST they skip, exactly like the characters ones. The
// expected rows are the fixture of testdata/seed/03-guild.sql (21 guilds) in the
// order measured by discovery/endpoint/api/v1/catalog/guilds/01-list.sql.

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()

	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		t.Skip("TEST_DB_HOST is not set — the integration tests need make testdb and make seed")
	}
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "3307"
	}
	user := os.Getenv("TEST_DB_USER")
	if user == "" {
		user = "acore"
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/?charset=utf8mb4&parseTime=true&timeout=5s&readTimeout=15s",
		user, os.Getenv("TEST_DB_PASSWORD"), host, port)

	pool, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, pool.PingContext(ctx))
	return pool
}

func integrationService(t *testing.T) *Service {
	t.Helper()
	return NewService(NewSQLCRepository(gendb.New(integrationDB(t))))
}

func listAll(t *testing.T) []Guild {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	entries, err := integrationService(t).List(ctx)
	require.NoError(t, err)
	return entries
}

func TestIntegrationGuildsDirectoryBaseline(t *testing.T) {
	entries := listAll(t)

	require.Len(t, entries, 21, "the whole seed guild table is the directory")
	ids := make(map[int32]string, len(entries))
	for _, e := range entries {
		require.NotEmpty(t, e.Name)
		ids[e.ID] = e.Name
	}
	for id := int32(1); id <= 21; id++ {
		assert.Containsf(t, ids, id, "seed guild %d is in the directory", id)
	}
	assert.Equal(t, "Restless Fools", ids[21])
	assert.Equal(t, "Order of Dusk", ids[1])
}

func TestIntegrationGuildsDirectoryOrder(t *testing.T) {
	entries := listAll(t)
	require.Len(t, entries, 21)

	// The head of the list, read from 01-list.sql section 4.
	assert.Equal(t, []Guild{
		{ID: 8, Name: "Apocalyptic Lament"},
		{ID: 6, Name: "Border Knights"},
		{ID: 4, Name: "Brotherhood of Twilight"},
	}, entries[:3])
	assert.Equal(t, Guild{ID: 17, Name: "White Tower"}, entries[len(entries)-1])

	// The utf8mb4_unicode_ci pairs the byte order of the seed names reproduces:
	// "Border" before "Brotherhood" (o < r), "Restless" before "Restoration"
	// (l < r), "Shadow" before "Shattered" (d < t), "Darkside" before "Death".
	pos := map[int32]int{}
	for i, e := range entries {
		pos[e.ID] = i
	}
	assert.Less(t, pos[6], pos[4], "Border Knights before Brotherhood of Twilight")
	assert.Less(t, pos[21], pos[14], "Restless Fools before Restoration of the Mind")
	assert.Less(t, pos[9], pos[12], "Shadow Ghosts before Shattered Legacy")
	assert.Less(t, pos[13], pos[16], "Darkside of Initium before Death Collaboration")

	// The full page is monotonic in name. The seed names are ASCII, so a
	// byte-wise comparison of the lowercased strings is the same order the
	// utf8mb4_unicode_ci collation produced; a non-ASCII name would need the
	// collation itself, which is why the pair checks above carry the real proof.
	for i := 1; i < len(entries); i++ {
		a, b := strings.ToLower(entries[i-1].Name), strings.ToLower(entries[i].Name)
		assert.LessOrEqualf(t, a, b, "row %d %q after row %d %q", i, entries[i].Name, i-1, entries[i-1].Name)
	}
}

// The directory and the character list speak about the same guilds: every guild
// row appears here, and the 21 seeded guilds all have members (01-list.sql
// section 5), so both endpoints see the same 21 ids.
func TestIntegrationGuildsDirectoryMatchesCharacterList(t *testing.T) {
	entries := listAll(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool := integrationDB(t)

	var withMembers int
	require.NoError(t, pool.QueryRowContext(ctx,
		"SELECT COUNT(DISTINCT guildid) FROM acore_characters.guild_member").Scan(&withMembers))
	assert.Equal(t, len(entries), withMembers, "seed: every listed guild has members")
}
