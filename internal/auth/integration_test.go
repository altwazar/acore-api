package auth

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gendb "github.com/altwazar/acore-api/db/gen/auth"
)

// Integration tests run against the seeded test database (make testdb + make seed); without
// TEST_DB_HOST they skip, exactly like the db package ones. What they check is the part the
// unit tests cannot: that the queries of db/queries/auth/auth.sql find the rows the seed
// writes, that the SRP6 pairs in testdata/seed/15-account-auth.sql really authenticate the
// passwords the fixtures state, and that the ban expressions read the ban rows the way
// discovery/endpoint/api/v1/auth/02-verify-auth-fixtures.sql says they do.
//
// The login path is read-only, which is the same grant the API's database user has.

const (
	fixtureSecret = "0123456789abcdef0123456789abcdef"
	fixtureIssuer = "acore-api-integration"
)

func integrationService(t *testing.T, realmID int32) *Service {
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

	tokens, err := NewTokens(fixtureSecret, fixtureIssuer, time.Hour)
	require.NoError(t, err)

	return NewService(NewSQLCRepository(gendb.New(pool)), tokens, realmID,
		slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})))
}

func login(t *testing.T, svc *Service, username, password, ip string) (*LoginResult, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return svc.Login(ctx, username, password, ip)
}

func TestIntegrationLoginAgainstTheFixtures(t *testing.T) {
	svc := integrationService(t, -1)

	// The fixture table, stated as the login answers. testdata/seed/15-account-auth.sql owns
	// the rows; discovery/endpoint/api/v1/auth/02-verify-auth-fixtures.sql states the same
	// expectations in SQL.
	type want struct {
		err error
		id  uint32
	}
	for _, tc := range []struct {
		username string
		password string
		want     want
	}{
		{"TESTUSER", "passuser", want{id: 9001}},
		{"testuser", "passuser", want{id: 9001}},
		{"TESTUSER", "PASSUSER", want{id: 9001}},
		{"TESTGM", "passgm", want{id: 9002}},
		{"TESTADMIN", "passadmin", want{id: 9003}},
		// A ban row whose unbandate is behind us.
		{"TESTEXPIRED", "passexpired", want{id: 9007}},
		// Refusals.
		{"TESTUSER", "wrongpass", want{err: ErrBadCredentials}},
		{"NOSUCHACCOUNT", "passuser", want{err: ErrBadCredentials}},
		// TESTMULTI's verifier is zeroed on purpose: no password can match it.
		{"TESTMULTI", "passmulti", want{err: ErrBadCredentials}},
		{"TESTLOCKED", "passlocked", want{err: ErrAccountLocked}},
		{"TESTBANNED", "passbanned", want{err: ErrAccountBanned}},
		{"TESTUNFLAG", "passunflag", want{err: ErrAccountBanned}},
		{"RNDBOT9001", "passbot", want{err: ErrBotAccount}},
	} {
		result, err := login(t, svc, tc.username, tc.password, "198.51.100.9")
		if tc.want.err != nil {
			require.Errorf(t, err, "%s/%s", tc.username, tc.password)
			assert.ErrorIs(t, err, tc.want.err, "%s/%s", tc.username, tc.password)
			continue
		}
		require.NoErrorf(t, err, "%s/%s", tc.username, tc.password)
		assert.Equal(t, tc.want.id, result.Account.ID, "%s", tc.username)
	}
}

// The password material never travels out of the service: the login answer carries the card,
// and the card has no salt, no verifier and no session key.
func TestIntegrationTokenRoundTripAgainstTheFixtures(t *testing.T) {
	svc := integrationService(t, -1)

	result, err := login(t, svc, "TESTGM", "passgm", "198.51.100.9")
	require.NoError(t, err)

	claims, err := svc.tokens.Verify(result.Token.Value)
	require.NoError(t, err)
	id, err := claims.AccountID()
	require.NoError(t, err)
	assert.Equal(t, uint32(9002), id)
	assert.Equal(t, "TESTGM", claims.Username)
	assert.Equal(t, uint8(2), claims.GMLevel)
	assert.False(t, claims.IsBot)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	account, err := svc.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "TESTGM", account.Username)
	assert.Equal(t, "ruRU", account.Locale, "the locale column of the fixture")
	assert.Equal(t, uint8(2), account.Expansion)
	assert.Equal(t, int64(1767614400), account.JoinEpoch)
	assert.Zero(t, account.LastLoginEpoch, "last_login is NULL in the fixture")
	assert.Equal(t, uint32(7200), account.TimePlayed)
}

// TESTREALM holds a grant for RealmID 1 only, so the configured realm is what decides its
// security level: -1 (every realm) does not match a named grant, realm 1 does.
func TestIntegrationRealmChoosesTheAccessGrant(t *testing.T) {
	for _, tc := range []struct {
		realmID int32
		gmlevel uint8
	}{
		{-1, 0},
		{1, 2},
	} {
		svc := integrationService(t, tc.realmID)

		result, err := login(t, svc, "TESTREALM", "passrealm", "198.51.100.9")
		require.NoErrorf(t, err, "realm %d", tc.realmID)
		assert.Equalf(t, tc.gmlevel, result.Account.GMLevel, "realm %d", tc.realmID)
	}
}

// TESTMULTI is granted twice (level 1 on every realm, level 3 on realm 4). The single row the
// query returns has to carry the level that applies, which is what MAX() in the subquery is
// for - a plain join would multiply the row instead.
func TestIntegrationTheHighestGrantOfTheRealmWins(t *testing.T) {
	for _, tc := range []struct {
		realmID int32
		gmlevel uint8
	}{
		{-1, 1},
		{4, 3},
		{2, 1},
	} {
		svc := integrationService(t, tc.realmID)

		account, found, err := svc.repo.AccountByID(context.Background(), 9010, tc.realmID)
		require.NoErrorf(t, err, "realm %d", tc.realmID)
		require.True(t, found)
		assert.Equalf(t, tc.gmlevel, account.GMLevel, "realm %d", tc.realmID)
	}
}

// ip_banned is read for the address of the request, and the account's own ban is read after
// the password: the fixtures use TEST-NET-2 addresses (RFC 5737) for both cases.
func TestIntegrationBansComeFromTheTables(t *testing.T) {
	svc := integrationService(t, -1)

	for _, tc := range []struct {
		ip   string
		want error
	}{
		{"198.51.100.7", ErrIPBanned}, // live ban
		{"198.51.100.8", nil},         // a ban that is over
		{"198.51.100.9", nil},         // no row at all
	} {
		_, err := login(t, svc, "TESTUSER", "passuser", tc.ip)
		if tc.want == nil {
			require.NoErrorf(t, err, "address %s", tc.ip)
			continue
		}
		assert.ErrorIsf(t, err, tc.want, "address %s", tc.ip)
	}
}

// A token naming an account that no longer exists is the one case where a valid signature has
// to be refused by the handler: the row it describes is gone.
func TestIntegrationMeOfADeletedAccount(t *testing.T) {
	svc := integrationService(t, -1)

	_, found, err := svc.repo.AccountByID(context.Background(), 424242, -1)
	require.NoError(t, err)
	require.False(t, found, "the test database has no such account")

	_, err = svc.Me(context.Background(), 424242)
	assert.ErrorIs(t, err, ErrAccountGone)
}

// The bot rule is the account name: acore_auth has no bot column, and the API refuses the
// accounts the playerbot module created.
func TestIntegrationBotFlagFromTheAccountName(t *testing.T) {
	svc := integrationService(t, -1)

	account, found, err := svc.repo.AccountByName(context.Background(), "rndbot9001", -1)
	require.NoError(t, err)
	require.True(t, found, "the seed names the bot account RNDBOT9001")
	assert.True(t, account.IsBot)

	// A real fixture account is not a bot, whatever its name's case.
	account, found, err = svc.repo.AccountByName(context.Background(), "testuser", -1)
	require.NoError(t, err)
	require.True(t, found)
	assert.False(t, account.IsBot)
}
