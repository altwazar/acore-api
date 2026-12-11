package auth

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRepository stands in for acore_auth. It answers the way the seeded fixtures do
// (testdata/seed/15-account-auth.sql), records every call it received in order, and can be
// told to fail - the order of the calls is what proves the checks of Service.Login run in the
// documented sequence, which no answer body shows.
type fakeRepository struct {
	accounts  map[string]*SecretAccount // keyed by the stored name, upper-cased like the column's collation
	cards     map[uint32]*Account
	banned    map[uint32]bool
	ipBans    map[string]bool
	calls     []string
	realmSeen []int32
	failOn    string
	failErr   error
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		accounts: map[string]*SecretAccount{},
		cards:    map[uint32]*Account{},
		banned:   map[uint32]bool{},
		ipBans:   map[string]bool{"198.51.100.7": true},
	}
}

// addFixture stores one account of the fixture table, with the SRP6 pair the seed holds.
func (f *fakeRepository) addFixture(id uint32, username, password string, saltHex, verifierHex string) *SecretAccount {
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		panic(err)
	}
	verifier, err := hex.DecodeString(verifierHex)
	if err != nil {
		panic(err)
	}
	account := &SecretAccount{
		Account: Account{
			ID: id, Username: username, Locale: "enUS", Expansion: 2,
			JoinEpoch: 1767614400, LastLoginEpoch: 1777635756, TimePlayed: 3600,
		},
		Salt: salt, Verifier: verifier,
	}
	f.accounts[strings.ToUpper(username)] = account
	f.cards[id] = &account.Account
	return account
}

func (f *fakeRepository) fail(at string) {
	f.failOn = at
	f.failErr = errors.New("the database is unavailable")
}

func (f *fakeRepository) maybeFail(method string) error {
	f.calls = append(f.calls, method)
	if f.failOn == method {
		return f.failErr
	}
	return nil
}

func (f *fakeRepository) AccountByName(_ context.Context, username string, realmID int32) (*SecretAccount, bool, error) {
	if err := f.maybeFail("AccountByName"); err != nil {
		return nil, false, err
	}
	f.realmSeen = append(f.realmSeen, realmID)
	account, ok := f.accounts[strings.ToUpper(strings.TrimSpace(username))]
	return account, ok, nil
}

func (f *fakeRepository) AccountByID(_ context.Context, id uint32, realmID int32) (*Account, bool, error) {
	if err := f.maybeFail("AccountByID"); err != nil {
		return nil, false, err
	}
	f.realmSeen = append(f.realmSeen, realmID)
	account, ok := f.cards[id]
	return account, ok, nil
}

func (f *fakeRepository) AccountBanned(_ context.Context, id uint32) (bool, error) {
	if err := f.maybeFail("AccountBanned"); err != nil {
		return false, err
	}
	return f.banned[id], nil
}

func (f *fakeRepository) IPBanned(_ context.Context, ip string) (bool, error) {
	if err := f.maybeFail("IPBanned"); err != nil {
		return false, err
	}
	return f.ipBans[ip], nil
}

// fixtureService builds the service over the fake repository and the fixture accounts, with
// the same token settings the API runs with.
func fixtureService(t *testing.T, repo *fakeRepository, realmID int32) *Service {
	t.Helper()

	for _, tc := range []struct {
		id       uint32
		username string
		password string
		salt     string
		verifier string
	}{
		{9001, "TESTUSER", "passuser", fixtureVectors[0].salt, fixtureVectors[0].verifier},
		{9002, "TESTGM", "passgm", fixtureVectors[1].salt, fixtureVectors[1].verifier},
		{9005, "TESTLOCKED", "passlocked", fixtureVectors[4].salt, fixtureVectors[4].verifier},
		{9006, "TESTBANNED", "passbanned", fixtureVectors[5].salt, fixtureVectors[5].verifier},
		{9007, "TESTEXPIRED", "passexpired", fixtureVectors[6].salt, fixtureVectors[6].verifier},
		{9008, "RNDBOT9001", "passbot", fixtureVectors[7].salt, fixtureVectors[7].verifier},
		{9009, "TESTUNFLAG", "passunflag", fixtureVectors[8].salt, fixtureVectors[8].verifier},
	} {
		repo.addFixture(tc.id, tc.username, tc.password, tc.salt, tc.verifier)
	}
	// The states the seed states for these accounts.
	repo.accounts["TESTLOCKED"].Locked = true
	repo.accounts["TESTGM"].GMLevel = 2
	repo.accounts["TESTGM"].LastLoginEpoch = 0
	repo.accounts["TESTGM"].Locale = "ruRU"
	repo.accounts["RNDBOT9001"].IsBot = true
	repo.banned[9006] = true // permanent ban
	repo.banned[9009] = true // active flag cleared, unbandate in the future: still banned
	// 9007 TESTEXPIRED has a ban row whose unbandate is behind us, so it is not banned.

	return NewService(repo, testTokens(t, testSecret, testIssuer, testTokenTTL), realmID,
		slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})))
}

func TestLoginRefusesEmptyCredentialsWithoutAskingTheDatabase(t *testing.T) {
	repo := newFakeRepository()
	svc := fixtureService(t, repo, -1)

	for _, tc := range []struct{ name, password string }{
		{"", "passuser"},
		{"   ", "passuser"},
		{"TESTUSER", ""},
		{"", ""},
	} {
		_, err := svc.Login(context.Background(), tc.name, tc.password, "198.51.100.1")
		assert.ErrorIs(t, err, ErrBadCredentials, "username %q password %q", tc.name, tc.password)
	}
	assert.Empty(t, repo.calls, "an empty form is not an attempt worth a query")
}

// A banned address is refused before anything else: it must not cost a password check, and
// the answer must not confirm that the named account exists.
func TestLoginRefusesABannedAddressFirst(t *testing.T) {
	repo := newFakeRepository()
	svc := fixtureService(t, repo, -1)

	_, err := svc.Login(context.Background(), "TESTUSER", "passuser", "198.51.100.7")
	assert.ErrorIs(t, err, ErrIPBanned)
	assert.Equal(t, []string{"IPBanned"}, repo.calls)

	// An address with no ban row is the normal case, not an error.
	repo.calls = nil
	result, err := svc.Login(context.Background(), "TESTUSER", "passuser", "198.51.100.9")
	require.NoError(t, err)
	assert.Equal(t, uint32(9001), result.Account.ID)
}

// An unknown name and a wrong password are one answer, and neither of them reaches the ban
// questions - those would confirm that the account exists.
func TestLoginMakesUnknownNamesAndWrongPasswordLookTheSame(t *testing.T) {
	repo := newFakeRepository()
	svc := fixtureService(t, repo, -1)

	_, err := svc.Login(context.Background(), "NOSUCHACCOUNT", "passuser", "198.51.100.1")
	require.ErrorIs(t, err, ErrBadCredentials)
	assert.Equal(t, []string{"IPBanned", "AccountByName"}, repo.calls)

	repo.calls = nil
	_, err = svc.Login(context.Background(), "TESTUSER", "wrongpass", "198.51.100.1")
	require.ErrorIs(t, err, ErrBadCredentials)
	assert.Equal(t, []string{"IPBanned", "AccountByName"}, repo.calls)

	// The lock and ban answers are held back from someone who does not know the password.
	repo.calls = nil
	_, err = svc.Login(context.Background(), "TESTBANNED", "wrongpass", "198.51.100.1")
	require.ErrorIs(t, err, ErrBadCredentials)
	assert.NotContains(t, repo.calls, "AccountBanned")
}

func TestLoginRefusesAccountsThatMayNotHoldAToken(t *testing.T) {
	svc := fixtureService(t, newFakeRepository(), -1)

	for _, tc := range []struct {
		username string
		password string
		want     error
	}{
		{"TESTLOCKED", "passlocked", ErrAccountLocked},
		{"RNDBOT9001", "passbot", ErrBotAccount},
		{"TESTBANNED", "passbanned", ErrAccountBanned},
		{"TESTUNFLAG", "passunflag", ErrAccountBanned},
	} {
		_, err := svc.Login(context.Background(), tc.username, tc.password, "198.51.100.1")
		assert.ErrorIs(t, err, tc.want, "%s", tc.username)
	}
}

func TestLoginAcceptsWhatTheFixturesSayIsAllowed(t *testing.T) {
	svc := fixtureService(t, newFakeRepository(), -1)

	for _, tc := range []struct {
		username string
		password string
		account  uint32
	}{
		{"TESTUSER", "passuser", 9001},
		{"TESTGM", "passgm", 9002},
		// A ban row whose unbandate is behind us does not forbid a login.
		{"TESTEXPIRED", "passexpired", 9007},
		// The column is utf8mb4_unicode_ci, and the hash is case-insensitive on both halves.
		{"testuser", "passuser", 9001},
		{"  TESTUSER  ", "PassUser", 9001},
	} {
		result, err := svc.Login(context.Background(), tc.username, tc.password, "198.51.100.1")
		require.NoErrorf(t, err, "%s/%s", tc.username, tc.password)
		assert.Equal(t, tc.account, result.Account.ID)

		claims, err := svc.tokens.Verify(result.Token.Value)
		require.NoError(t, err)
		id, err := claims.AccountID()
		require.NoError(t, err)
		assert.Equal(t, tc.account, id)
	}
}

func TestLoginCarriesTheStateOfTheRowIntoTheToken(t *testing.T) {
	svc := fixtureService(t, newFakeRepository(), -1)

	result, err := svc.Login(context.Background(), "TESTGM", "passgm", "198.51.100.1")
	require.NoError(t, err)

	assert.Equal(t, "TESTGM", result.Account.Username)
	assert.Equal(t, uint8(2), result.Account.GMLevel)
	assert.False(t, result.Account.IsBot)

	claims, err := svc.tokens.Verify(result.Token.Value)
	require.NoError(t, err)
	assert.Equal(t, "9002", claims.Subject)
	assert.Equal(t, "TESTGM", claims.Username)
	assert.Equal(t, uint8(2), claims.GMLevel)
}

// The realm decides which account_access grant counts; both queries are asked with the
// configured value.
func TestLoginAndMeAskForTheConfiguredRealm(t *testing.T) {
	repo := newFakeRepository()
	svc := fixtureService(t, repo, 1)

	_, err := svc.Login(context.Background(), "TESTUSER", "passuser", "198.51.100.1")
	require.NoError(t, err)
	_, err = svc.Me(context.Background(), 9001)
	require.NoError(t, err)

	assert.Equal(t, []int32{1, 1}, repo.realmSeen)
}

// A row may store its name in any case (the bot module writes lower-case names); the verifier
// of such a row is still the one this code computes, because the fold of the server's
// registration path normalizes basic latin names.
func TestLoginUsesTheRowNotTheTypedSpelling(t *testing.T) {
	repo := newFakeRepository()
	svc := fixtureService(t, repo, -1)

	stored := repo.accounts["TESTUSER"]
	stored.Username = "Testuser"

	result, err := svc.Login(context.Background(), "testuser", "passuser", "198.51.100.1")
	require.NoError(t, err)
	assert.Equal(t, "Testuser", result.Account.Username, "the card repeats the spelling of the row")
}

func TestLoginReportsDatabaseFailuresAsThemselves(t *testing.T) {
	for _, method := range []string{"IPBanned", "AccountByName", "AccountBanned"} {
		repo := newFakeRepository()
		svc := fixtureService(t, repo, -1)
		repo.fail(method)

		_, err := svc.Login(context.Background(), "TESTBANNED", "passbanned", "198.51.100.1")
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrBadCredentials, "a broken database is not a wrong password")
		assert.NotErrorIs(t, err, ErrAccountBanned)
		assert.ErrorContains(t, err, "the database is unavailable")
	}
}

func TestMeReadsTheCurrentStateOfTheAccount(t *testing.T) {
	repo := newFakeRepository()
	svc := fixtureService(t, repo, -1)

	account, err := svc.Me(context.Background(), 9002)
	require.NoError(t, err)
	assert.Equal(t, "TESTGM", account.Username)
	assert.Equal(t, uint8(2), account.GMLevel)
	assert.Equal(t, "ruRU", account.Locale)
	assert.Zero(t, account.LastLoginEpoch, "last_login is NULL in the fixture")

	// A token outliving its account: the signature is still valid, the row is not.
	_, err = svc.Me(context.Background(), 424242)
	assert.ErrorIs(t, err, ErrAccountGone)

	repo.cards = map[uint32]*Account{}
	repo.fail("AccountByID")
	_, err = svc.Me(context.Background(), 9001)
	assert.ErrorContains(t, err, "the database is unavailable")
}
