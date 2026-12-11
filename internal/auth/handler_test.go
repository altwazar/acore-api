package auth

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// handlerRouter mounts the feature the way cmd/api/app.go does: the engine, the bearer
// middleware with the same allowlist, then the two routes. A test that goes through this
// router checks the contract the endpoint promises, not just the handler function.
//
// The limiter is passed in, so a test can decide whether throttling is part of the run; the
// wiring always passes one.
func handlerRouter(t *testing.T, svc *Service, limiter *LoginLimiter) (*gin.Engine, *Tokens) {
	t.Helper()

	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)
	if svc == nil {
		svc = NewService(newFakeRepository(), tokens, -1, discardLogger())
	}
	logger := discardLogger()

	engine := httpx.NewRouter(httpx.Options{Logger: logger})
	engine.Use(RequireAuth(tokens, PublicRoutes{
		Paths:    []string{httpx.HealthPath, httpx.ReadyPath, TokenPath},
		Prefixes: []string{"/api/v1/catalog/"},
	}, logger))
	NewHandler(svc, limiter, logger).Register(engine)
	return engine, tokens
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func postLogin(t *testing.T, engine *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func loginBody(username, password string) string {
	raw, err := json.Marshal(gin.H{"username": username, "password": password})
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// envelope is the success shape of the whole API: {"data": ...} with meta omitted for a single
// object.
type envelope struct {
	Data json.RawMessage `json:"data"`
	Meta json.RawMessage `json:"meta"`
}

func decodeData(t *testing.T, w *httptest.ResponseRecorder, into any) {
	t.Helper()

	var env envelope
	require.NoErrorf(t, json.Unmarshal(w.Body.Bytes(), &env), "body %s", w.Body.String())
	assert.Empty(t, env.Meta, "a single object has no meta block")
	require.NoErrorf(t, json.Unmarshal(env.Data, into), "body %s", w.Body.String())
}

func TestHandlerIssuesATokenForAFixtureAccount(t *testing.T) {
	engine, tokens := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), nil)

	w := postLogin(t, engine, loginBody("TESTGM", "passgm"))
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	var card TokenCard
	decodeData(t, w, &card)
	assert.Equal(t, "Bearer", card.TokenType)
	assert.Equal(t, uint32(9002), card.Account.ID)
	assert.Equal(t, "TESTGM", card.Account.Username)
	assert.Equal(t, uint8(2), card.Account.GMLevel)
	assert.Equal(t, "GameMaster", *card.Account.GMLevelName)
	assert.Equal(t, "2026-01-05T12:00:00Z", *card.Account.JoinDate)
	assert.Nil(t, card.Account.LastLoginDate, "the fixture has last_login NULL")

	// The token the answer hands out is the one the middleware accepts: that is the whole
	// point of the endpoint, and it is what a client does next.
	claims, err := tokens.Verify(card.Token)
	require.NoError(t, err)
	assert.Equal(t, "9002", claims.Subject)

	issuedAt, err := time.Parse(time.RFC3339, card.IssuedAt)
	require.NoError(t, err)
	expiry, err := time.Parse(time.RFC3339, card.ExpiresAt)
	require.NoError(t, err)
	assert.Equal(t, testTokenTTL, expiry.Sub(issuedAt), "the answer states the configured lifetime")
}

// A malformed body is answered in the error format with the shape the client should have
// sent; the decoder's own message names Go types and is not for the client.
func TestHandlerRefusesABodyThatIsNotALoginForm(t *testing.T) {
	engine, _ := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), nil)

	for _, tc := range []struct{ body, detail string }{
		{"", `a JSON body shaped {"username": "...", "password": "..."}`},
		{"not json", `a JSON body shaped {"username": "...", "password": "..."}`},
		{`{"username": 12, "password": "x"}`, `a JSON body shaped {"username": "...", "password": "..."}`},
		{`{"username": "", "password": ""}`, "Both username and password are required"},
		{`{"username": "   ", "password": "passuser"}`, "Both username and password are required"},
		{`{"username": "TESTUSER"}`, "Both username and password are required"},
		{`{"username": "` + strings.Repeat("A", 33) + `", "password": "x"}`, "An account name is at most 32 characters"},
	} {
		w := postLogin(t, engine, tc.body)
		require.Equalf(t, http.StatusBadRequest, w.Code, "body %q", tc.body)
		assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
		var problem httpx.Problem
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
		assert.Equal(t, http.StatusBadRequest, problem.Status)
		assert.Equal(t, "Bad Request", problem.Title)
		assert.Equal(t, TokenPath, problem.Instance)
		assert.Equal(t, tc.detail, problem.Detail)
	}
}

// The login route is reachable without a token - it is the route that hands one out - while
// the account route behind the same middleware is not. Both answer 401 for their own reasons,
// so the test tells them apart by the text: the middleware says a token is needed, the
// handler says the credentials are not.
func TestHandlerLoginIsPublicAndMeIsNot(t *testing.T) {
	engine, _ := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), nil)

	w := postLogin(t, engine, loginBody("TESTUSER", "wrongpass"))
	require.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), ErrBadCredentials.Error())
	assert.NotContains(t, w.Body.String(), "A bearer token is required")

	w = doRequest(t, engine, http.MethodGet, MePath, "")
	require.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "A bearer token is required")
}

func TestHandlerAnswersTheRefusalsOfTheService(t *testing.T) {
	for _, tc := range []struct {
		username string
		password string
		status   int
		detail   string
	}{
		{"NOSUCHACCOUNT", "anything", http.StatusUnauthorized, "Invalid username or password"},
		{"TESTUSER", "wrongpass", http.StatusUnauthorized, "Invalid username or password"},
		{"TESTLOCKED", "passlocked", http.StatusForbidden, "The account is locked"},
		{"TESTBANNED", "passbanned", http.StatusForbidden, "The account is banned by the server administration"},
		{"TESTUNFLAG", "passunflag", http.StatusForbidden, "The account is banned by the server administration"},
		{"RNDBOT9001", "passbot", http.StatusForbidden, "Bot accounts cannot obtain a token"},
	} {
		engine, _ := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), nil)

		w := postLogin(t, engine, loginBody(tc.username, tc.password))
		require.Equalf(t, tc.status, w.Code, "%s/%s", tc.username, tc.password)
		assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))

		var problem httpx.Problem
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
		assert.Equal(t, tc.detail, problem.Detail)

		// A 401 from this route challenges the credentials it actually reads - a name and a
		// password - and neither answer leaks the reason a check failed beyond what the
		// client may know.
		if tc.status == http.StatusUnauthorized {
			assert.Equal(t, loginChallenge, w.Header().Get("WWW-Authenticate"))
		}
		assert.NotContains(t, w.Body.String(), "salt")
		assert.NotContains(t, w.Body.String(), "verifier")
	}
}

// The client address is what the ban table and the throttle speak about, so the answer for a
// banned address has to be the ban, not the credentials.
func TestHandlerRefusesABannedAddress(t *testing.T) {
	engine, _ := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), nil)

	req := httptest.NewRequest(http.MethodPost, TokenPath, strings.NewReader(loginBody("TESTUSER", "passuser")))
	req.RemoteAddr = "198.51.100.7:5555"
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	require.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "This address is not allowed to sign in")
}

// The throttle is part of the login route: past the rate the answer is 429 and Retry-After
// tells the client when the window opens.
func TestHandlerThrottlesLoginAttempts(t *testing.T) {
	limiter, err := NewLoginLimiter("2-M")
	require.NoError(t, err)
	engine, _ := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), limiter)

	for i := 0; i < 2; i++ {
		w := postLogin(t, engine, loginBody("TESTUSER", "wrongpass"))
		require.Equalf(t, http.StatusUnauthorized, w.Code, "attempt %d", i+1)
	}

	w := postLogin(t, engine, loginBody("TESTUSER", "wrongpass"))
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
	retryAfter := w.Header().Get("Retry-After")
	require.NotEmpty(t, retryAfter, "a 429 has to say when the window opens")
	seconds, err := strconv.Atoi(retryAfter)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, seconds, 1, "a rounded-down zero would invite an immediate retry")
	assert.LessOrEqual(t, seconds, 60, "the window of this rate is a minute")

	var problem httpx.Problem
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
	assert.Equal(t, http.StatusTooManyRequests, problem.Status)
	assert.Contains(t, problem.Detail, "try again later")

	// A throttled name cannot log in either - the counter runs before the password check.
	w = postLogin(t, engine, loginBody("TESTUSER", "passuser"))
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
}

// A successful login clears the counters, so the client that gets in is not punished by its
// own earlier mistakes.
func TestHandlerSuccessClearsTheCounter(t *testing.T) {
	limiter, err := NewLoginLimiter("2-M")
	require.NoError(t, err)
	engine, _ := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), limiter)

	require.Equal(t, http.StatusUnauthorized, postLogin(t, engine, loginBody("TESTUSER", "wrong")).Code)
	require.Equal(t, http.StatusOK, postLogin(t, engine, loginBody("TESTUSER", "passuser")).Code)
	require.Equal(t, http.StatusUnauthorized, postLogin(t, engine, loginBody("TESTUSER", "wrong")).Code)
	assert.Equal(t, http.StatusOK, postLogin(t, engine, loginBody("TESTUSER", "passuser")).Code)
}

// A broken database is a 500, not a 401: a client must not be told to log in again when the
// server is the one that cannot answer.
func TestHandlerReportsDatabaseFailuresAsFiveHundred(t *testing.T) {
	for _, method := range []string{"IPBanned", "AccountByName", "AccountBanned"} {
		repo := newFakeRepository()
		svc := fixtureService(t, repo, -1)
		repo.fail(method)
		engine, _ := handlerRouter(t, svc, nil)

		w := postLogin(t, engine, loginBody("TESTBANNED", "passbanned"))
		require.Equalf(t, http.StatusInternalServerError, w.Code, "%s", method)
		assert.Contains(t, w.Body.String(), "Sign-in is unavailable, try again later")
		assert.NotContains(t, w.Body.String(), "the database is unavailable", "the internal text stays internal")
	}
}

// GET /auth/me reads the row again, so a changed level or locale shows up without a new login.
func TestHandlerMeReadsTheAccountOfTheToken(t *testing.T) {
	repo := newFakeRepository()
	engine, tokens := handlerRouter(t, fixtureService(t, repo, -1), nil)

	issued, err := tokens.Issue(Account{ID: 9002, Username: "TESTGM", GMLevel: 2}, time.Now())
	require.NoError(t, err)

	w := doRequest(t, engine, http.MethodGet, MePath, "Bearer "+issued.Value)
	require.Equal(t, http.StatusOK, w.Code)

	var card AccountCard
	decodeData(t, w, &card)
	assert.Equal(t, uint32(9002), card.ID)
	assert.Equal(t, "TESTGM", card.Username)
	assert.Equal(t, uint8(2), card.GMLevel)
	assert.Equal(t, "ruRU", card.Locale)
	assert.Nil(t, card.LastLoginDate)

	// The level changed in the database since the token was signed: the card says so.
	repo.cards[9002].GMLevel = 3
	w = doRequest(t, engine, http.MethodGet, MePath, "Bearer "+issued.Value)
	decodeData(t, w, &card)
	assert.Equal(t, uint8(3), card.GMLevel)
	assert.Equal(t, "Administrator", *card.GMLevelName)
}

// A token whose account was deleted is still a correctly signed token; the only honest answer
// is that the caller has to log in again.
func TestHandlerMeRefusesATokenWhoseAccountIsGone(t *testing.T) {
	engine, tokens := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), nil)

	issued, err := tokens.Issue(Account{ID: 424242, Username: "GONE"}, time.Now())
	require.NoError(t, err)

	w := doRequest(t, engine, http.MethodGet, MePath, "Bearer "+issued.Value)
	require.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "The account named in the token no longer exists")
	assert.Equal(t, httpx.InvalidTokenChallenge, w.Header().Get("WWW-Authenticate"),
		"the token is the thing this answer rejects")
}

// A login body of unbounded size is not worth reading on a public route: the two fields are
// short, and the game itself caps a name at 32 and a password at 16 characters.
func TestHandlerBoundsTheLoginBody(t *testing.T) {
	engine, _ := handlerRouter(t, fixtureService(t, newFakeRepository(), -1), nil)

	big := `{"username": "TESTUSER", "password": "` + strings.Repeat("a", loginBodyLimit) + `"}`
	w := postLogin(t, engine, big)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// The refusals of the auth feature are wire text: the client reads them as detail or as the
// error_description of a challenge. Cyrillic belongs to the game's data (character and item
// names) and never to a constant the API answers with, so the guard stays a Cyrillic guard
// even though every text the process prints is English too.
func TestAuthWireTextCarriesNoOperatorLanguage(t *testing.T) {
	assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", loginChallenge, "the challenge of the login route")

	for _, detail := range []string{noTokenDetail, expiredTokenDetail, badTokenDetail} {
		assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", detail, "the detail %q", detail)
	}
	for _, refusal := range []error{
		ErrBadCredentials, ErrAccountLocked, ErrAccountBanned,
		ErrIPBanned, ErrBotAccount, ErrAccountGone,
	} {
		assert.NotRegexp(t, "[\\x{0400}-\\x{04FF}]", refusal.Error(), "the login refusal %v", refusal)
	}
}
