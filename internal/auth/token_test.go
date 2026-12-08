package auth

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testSecret is a key of exactly the shortest length the settings accept, so a test that
// builds tokens does not accidentally rely on a longer one.
const (
	testSecret   = "0123456789abcdef0123456789abcdef"
	testIssuer   = "acore-api-test"
	testTokenTTL = time.Hour
)

func testTokens(t *testing.T, secret, issuer string, ttl time.Duration) *Tokens {
	t.Helper()

	tokens, err := NewTokens(secret, issuer, ttl)
	require.NoError(t, err)
	return tokens
}

func playerAccount() Account {
	return Account{ID: 9001, Username: "TESTUSER", Locale: "enUS", Expansion: 2, GMLevel: 0}
}

func TestNewTokensRejectsUnusableSettings(t *testing.T) {
	for _, tc := range []struct {
		name   string
		secret string
		issuer string
		ttl    time.Duration
	}{
		{"short secret", strings.Repeat("a", minSecretLength-1), testIssuer, testTokenTTL},
		{"empty secret", "", testIssuer, testTokenTTL},
		{"empty issuer", testSecret, "", testTokenTTL},
		{"zero ttl", testSecret, testIssuer, 0},
		{"negative ttl", testSecret, testIssuer, -time.Minute},
	} {
		_, err := NewTokens(tc.secret, tc.issuer, tc.ttl)
		assert.Error(t, err, tc.name)
	}

	// The shortest accepted secret is the one the settings promise is enough.
	_, err := NewTokens(strings.Repeat("a", minSecretLength), testIssuer, testTokenTTL)
	require.NoError(t, err)
}

func TestIssueThenVerifyReturnsTheAccountState(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)
	// A login that happened an hour ago: a token fixed to a future moment would be refused
	// by its own not-before claim, which is a different test.
	now := time.Now().Add(-30 * time.Minute).UTC().Truncate(time.Second)

	account := playerAccount()
	account.GMLevel = 2
	account.IsBot = false

	issued, err := tokens.Issue(account, now)
	require.NoError(t, err)
	assert.Equal(t, now, issued.IssuedAt)
	assert.Equal(t, now.Add(testTokenTTL), issued.ExpiresAt)
	assert.NotEmpty(t, issued.Value)

	claims, err := tokens.Verify(issued.Value)
	require.NoError(t, err)
	assert.Equal(t, "9001", claims.Subject)
	assert.Equal(t, "TESTUSER", claims.Username)
	assert.Equal(t, uint8(2), claims.GMLevel)
	assert.False(t, claims.IsBot)
	assert.Equal(t, testIssuer, claims.Issuer)

	id, err := claims.AccountID()
	require.NoError(t, err)
	assert.Equal(t, uint32(9001), id)
}

// A token carries no expiry when its account has none of its own: Issue is given the moment
// of login and adds the configured lifetime itself.
func TestIssueUsesTheCurrentTimeWhenNoneIsGiven(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, time.Minute)

	before := time.Now()
	issued, err := tokens.Issue(playerAccount(), time.Time{})
	require.NoError(t, err)

	assert.False(t, issued.IssuedAt.IsZero())
	assert.WithinDuration(t, before.Add(time.Minute), issued.ExpiresAt, 5*time.Second)
}

func TestClaimsAccountIDRejectsANonNumericSubject(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)

	// A token signed by this API but naming something that is not an account id: the
	// middleware has to refuse it, otherwise a handler would read a zero id as an account.
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    testIssuer,
			Subject:   "not-an-id",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		Username: "TESTUSER",
	}
	value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	require.NoError(t, err)

	parsed, err := tokens.Verify(value)
	require.NoError(t, err, "the signature is fine, only the subject is wrong")
	_, err = parsed.AccountID()
	assert.Error(t, err)
}

// The signature is the whole trust of a token: anything signed with another key, or with no
// key at all, is not a token this API issued.
func TestVerifyRejectsForeignKeys(t *testing.T) {
	own := testTokens(t, testSecret, testIssuer, testTokenTTL)
	issued, err := own.Issue(playerAccount(), time.Now())
	require.NoError(t, err)

	other := testTokens(t, "ffffffffffffffffffffffffffffffff", testIssuer, testTokenTTL)
	_, err = other.Verify(issued.Value)
	assert.Error(t, err, "a token signed with another secret")

	_, err = own.Verify(strings.Replace(issued.Value, ".", ".x.", 1))
	assert.Error(t, err, "a tampered signature")

	_, err = own.Verify(issued.Value + "junk")
	assert.Error(t, err, "a truncated token")

	_, err = own.Verify("")
	assert.Error(t, err, "an empty token")
}

// alg is attacker-controlled text inside the token, so it has to be checked rather than
// trusted: "none" is the classic way to present a token a server never signed, and an
// algorithm the server does not use must not be accepted because its bytes happen to line up.
func TestVerifyRejectsOtherAlgorithms(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)

	for _, alg := range []string{"none", "None", "HS512", "HS384", "RS256", "ES256", ""} {
		value := tokenWithAlg(t, tokens, alg)
		_, err := tokens.Verify(value)
		assert.Errorf(t, err, "alg %q must not be accepted", alg)
	}
}

// tokenWithAlg writes a token whose header names alg and whose body is a valid claim set of
// this API. The signature is the honest HMAC one for every alg, so a rejection can only come
// from the header - which is exactly what is being tested.
func tokenWithAlg(t *testing.T, tokens *Tokens, alg string) string {
	t.Helper()

	payload, err := json.Marshal(Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    testIssuer,
			Subject:   "9001",
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			NotBefore: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
		Username: "TESTUSER",
	})
	require.NoError(t, err)

	header, err := json.Marshal(map[string]string{"alg": alg, "typ": "JWT"})
	require.NoError(t, err)

	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(payload)
	signature, err := jwt.SigningMethodHS256.Sign(unsigned, []byte(testSecret))
	require.NoError(t, err)
	return unsigned + "." + string(signature)
}

// The issuer is what tells this API's tokens from another service that happens to share the
// secret, so a token from elsewhere is refused even though its signature is valid.
func TestVerifyRejectsAnotherIssuer(t *testing.T) {
	own := testTokens(t, testSecret, testIssuer, testTokenTTL)
	elsewhere := testTokens(t, testSecret, "other-service", testTokenTTL)

	issued, err := elsewhere.Issue(playerAccount(), time.Now())
	require.NoError(t, err)

	_, err = own.Verify(issued.Value)
	assert.Error(t, err)
}

func TestVerifyRejectsExpiredAndFutureTokens(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, time.Minute)

	past := time.Now().Add(-2 * time.Hour)
	expired := signAt(t, tokens, past, time.Minute)
	_, err := tokens.Verify(expired)
	assert.ErrorIs(t, err, jwt.ErrTokenExpired)

	future := signAt(t, tokens, time.Now().Add(2*time.Hour), time.Minute)
	_, err = tokens.Verify(future)
	assert.ErrorIs(t, err, jwt.ErrTokenNotValidYet)

	// A token whose lifetime is a minute is accepted inside that minute.
	fresh := signAt(t, tokens, time.Now().Add(-time.Second), time.Minute)
	if _, err := tokens.Verify(fresh); err != nil {
		t.Fatalf("a token issued a second ago must still work: %v", err)
	}
}

// signAt signs a token whose window starts at issuedAt and lasts for lifetime, with the same
// key the Tokens under test verifies with.
func signAt(t *testing.T, tokens *Tokens, issuedAt time.Time, lifetime time.Duration) string {
	t.Helper()

	value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokens.issuer,
			Subject:   "9001",
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(issuedAt.Add(lifetime)),
			NotBefore: jwt.NewNumericDate(issuedAt),
		},
		Username: "TESTUSER",
	}).SignedString(tokens.secret)
	require.NoError(t, err)
	return value
}

// The claims the client sees are the fields of the contract: the id travels as a string
// because JWT says so, and no field of a token may be a password, a salt or a verifier.
func TestTokenJSONShape(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)

	issued, err := tokens.Issue(Account{ID: 9002, Username: "TESTGM", GMLevel: 2}, time.Now())
	require.NoError(t, err)

	dot := strings.Index(issued.Value, ".")
	require.Greater(t, dot, 0)
	lastDot := strings.LastIndex(issued.Value, ".")
	require.Greater(t, lastDot, dot)

	var header map[string]string
	require.NoError(t, json.Unmarshal(decodeSegment(t, issued.Value[:dot]), &header))
	assert.Equal(t, "HS256", header["alg"], "the algorithm the contract names")

	var claims map[string]any
	require.NoError(t, json.Unmarshal(decodeSegment(t, issued.Value[dot+1:lastDot]), &claims))
	assert.Equal(t, "9002", claims["sub"])
	assert.Equal(t, "TESTGM", claims["username"])
	assert.Equal(t, float64(2), claims["gmlevel"])
	assert.Equal(t, false, claims["isBot"])
	assert.Equal(t, testIssuer, claims["iss"])
	for _, secret := range []string{"salt", "verifier", "password", "sessionKey"} {
		assert.NotContains(t, claims, secret, "a token must not carry password material")
	}
}

func decodeSegment(t *testing.T, segment string) []byte {
	t.Helper()

	raw, err := base64.RawURLEncoding.DecodeString(segment)
	require.NoErrorf(t, err, "segment %q is not base64url", segment)
	return raw
}
