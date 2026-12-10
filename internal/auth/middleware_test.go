package auth

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// middlewareRouter mounts the middleware exactly as cmd/api/app.go does: first the engine,
// then RequireAuth, then the routes - so a route that is not in the allowlist cannot be
// reached past it, and neither can an unknown path.
func middlewareRouter(t *testing.T, tokens *Tokens) *gin.Engine {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	engine := httpx.NewRouter(httpx.Options{Logger: logger})
	engine.Use(RequireAuth(tokens, PublicRoutes{
		Paths:    []string{httpx.HealthPath, httpx.ReadyPath, TokenPath},
		Prefixes: []string{"/api/v1/catalog/"},
	}, logger))

	engine.GET("/api/v1/characters", func(c *gin.Context) { httpx.OK(c, http.StatusOK, gin.H{"ok": true}, nil) })
	engine.GET(MePath, func(c *gin.Context) {
		claims, ok := Current(c)
		if !ok {
			httpx.AbortUnauthorized(c, noTokenDetail)
			return
		}
		httpx.OK(c, http.StatusOK, gin.H{"sub": claims.Subject}, nil)
	})
	return engine
}

func doRequest(t *testing.T, engine *gin.Engine, method, target, authorization string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, target, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

func TestPublicRoutesAnswerWithoutAToken(t *testing.T) {
	engine := middlewareRouter(t, testTokens(t, testSecret, testIssuer, testTokenTTL))

	for _, target := range []string{
		httpx.HealthPath, httpx.ReadyPath, TokenPath,
		"/api/v1/catalog/guilds", "/api/v1/catalog/locales?locale=ruRU",
	} {
		w := doRequest(t, engine, http.MethodGet, target, "")
		assert.NotEqual(t, http.StatusUnauthorized, w.Code, "%s must be reachable without a token", target)
	}

	// Everything else is closed, including paths that do not exist: the allowlist decides,
	// so a new endpoint is protected before anyone remembers to protect it.
	for _, target := range []string{
		"/api/v1/characters", MePath, "/api/v1/auth/token/extra", "/api/v1/guilds/21",
		"/api/v1/catalog", "/nothing-here",
	} {
		w := doRequest(t, engine, http.MethodGet, target, "")
		assert.Equal(t, http.StatusUnauthorized, w.Code, "%s must demand a token", target)
	}
}

// The allowlist is read on the cleaned path, so a request cannot borrow the openness of a
// public prefix by walking back out of it. gin routes the raw path and answers 404 for these,
// but the middleware must not depend on that: whatever resolves to a protected route asks for
// a token first, no matter what a router or a proxy in front of it does with the dots.
func TestAllowlistIsReadOnTheCleanedPath(t *testing.T) {
	public := PublicRoutes{
		Paths:    []string{httpx.HealthPath, httpx.ReadyPath, TokenPath},
		Prefixes: []string{"/api/v1/catalog/"},
	}

	for _, route := range []string{
		"/api/v1/catalog/../characters",
		"/api/v1/catalog/locales/../../characters",
		"/api/v1/./characters",
		"/api/v1/catalog/../../etc",
	} {
		assert.False(t, public.allows(route), "%s resolves to a protected route", route)
	}
	for _, route := range []string{
		httpx.HealthPath, httpx.ReadyPath, TokenPath,
		"/api/v1/catalog/guilds", "/api/v1/catalog//guilds", "/api/v1/catalog/locales/",
	} {
		assert.True(t, public.allows(route), "%s stays public", route)
	}

	engine := middlewareRouter(t, testTokens(t, testSecret, testIssuer, testTokenTTL))
	for _, target := range []string{"/api/v1/catalog/../characters", "/api/v1/characters/.."} {
		w := doRequest(t, engine, http.MethodGet, target, "")
		assert.Equal(t, http.StatusUnauthorized, w.Code, "%s must demand a token", target)
	}
}

// A 401 has to name the scheme and the body has to be the error format of the whole API, or
// the front end parses two kinds of failure.
func TestMissingTokenAnswers401WithAChallenge(t *testing.T) {
	engine := middlewareRouter(t, testTokens(t, testSecret, testIssuer, testTokenTTL))

	w := doRequest(t, engine, http.MethodGet, "/api/v1/characters", "")
	require.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, httpx.ProblemContentType+"; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, httpx.UnauthorizedChallenge, w.Header().Get("WWW-Authenticate"))
	assert.JSONEq(t, `{"type":"about:blank","title":"Unauthorized","status":401,"detail":"A bearer token is required","instance":"/api/v1/characters"}`, w.Body.String())
}

func TestBearerTokenIsReadFromTheHeader(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)
	engine := middlewareRouter(t, tokens)

	issued, err := tokens.Issue(playerAccount(), time.Now())
	require.NoError(t, err)

	for _, tc := range []struct {
		header string
		accept bool
		what   string
	}{
		{"Bearer " + issued.Value, true, "the scheme as written"},
		{"bearer " + issued.Value, true, "the scheme in lower case (RFC 7235)"},
		{"BEARER  " + issued.Value, true, "extra spaces around the value"},
		{issued.Value, false, "a bare token without the scheme"},
		{"Basic " + issued.Value, false, "another scheme"},
		{"Bearer ", false, "the scheme without a value"},
		{"Bearer " + issued.Value + " extra", false, "two values in one header"},
		{"Bearer " + strings.ReplaceAll(issued.Value, ".", "_"), false, "a broken token"},
	} {
		w := doRequest(t, engine, http.MethodGet, MePath, tc.header)
		if tc.accept {
			require.Equal(t, http.StatusOK, w.Code, "%s", tc.what)
			assert.Contains(t, w.Body.String(), `"sub":"9001"`)
		} else {
			assert.Equal(t, http.StatusUnauthorized, w.Code, "%s", tc.what)
		}
	}
}

// The two 401 texts the client can act on: a token that expired is refreshed, anything else
// means the token was never issued here.
func TestRejectedTokensSayWhyInTheWayTheClientCanActOn(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, time.Minute)
	engine := middlewareRouter(t, tokens)

	expired := signAt(t, tokens, time.Now().Add(-time.Hour), time.Minute)
	w := doRequest(t, engine, http.MethodGet, MePath, "Bearer "+expired)
	require.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "The token has expired")
	assert.Equal(t, httpx.InvalidTokenChallenge, w.Header().Get("WWW-Authenticate"),
		"a token was sent, so the challenge has to name the token as the problem")

	foreign := testTokens(t, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", testIssuer, time.Hour)
	otherSide, err := foreign.Issue(playerAccount(), time.Now())
	require.NoError(t, err)
	w = doRequest(t, engine, http.MethodGet, MePath, "Bearer "+otherSide.Value)
	require.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "The token was not accepted")
	assert.Equal(t, httpx.InvalidTokenChallenge, w.Header().Get("WWW-Authenticate"))

	// The reason a signature failed is never in the answer: it tells an attacker what the
	// server checked.
	assert.NotContains(t, w.Body.String(), "signature")
	assert.NotContains(t, w.Body.String(), "secret")
}

// A valid signature is not enough when the token does not name an account this API can read.
func TestTokenWithoutAnAccountIDIsRefused(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)
	engine := middlewareRouter(t, tokens)

	value, err := signedClaims(t, tokens, Claims{
		RegisteredClaims: claimsOf(testIssuer, "not-an-id", time.Hour),
		Username:         "TESTUSER",
	})
	require.NoError(t, err)

	w := doRequest(t, engine, http.MethodGet, MePath, "Bearer "+value)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// The issuer claim is what separates this API's tokens from another service's, even when the
// two share a secret.
func TestTokenOfAnotherIssuerIsRefused(t *testing.T) {
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)
	engine := middlewareRouter(t, tokens)

	value, err := signedClaims(t, tokens, Claims{
		RegisteredClaims: claimsOf("another-service", "9001", time.Hour),
		Username:         "TESTUSER",
	})
	require.NoError(t, err)

	w := doRequest(t, engine, http.MethodGet, MePath, "Bearer "+value)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// Current is the only way to read the caller, and it reports false behind a public route: a
// handler there must not invent a card out of nothing.
func TestCurrentReportsNoCallerBehindAPublicRoute(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	engine := httpx.NewRouter(httpx.Options{Logger: logger})
	tokens := testTokens(t, testSecret, testIssuer, testTokenTTL)
	engine.Use(RequireAuth(tokens, PublicRoutes{Paths: []string{TokenPath}}, logger))

	var publicCaller, privateCaller bool
	engine.POST(TokenPath, func(c *gin.Context) {
		_, publicCaller = Current(c)
	})
	engine.GET("/api/v1/characters", func(c *gin.Context) {
		_, privateCaller = Current(c)
	})

	doRequest(t, engine, http.MethodPost, TokenPath, "")
	doRequest(t, engine, http.MethodGet, "/api/v1/characters", "")
	assert.False(t, publicCaller, "a public route has no caller")
	assert.False(t, privateCaller, "the request carried no token, so the handler never ran")
}

func claimsOf(issuer, subject string, lifetime time.Duration) jwt.RegisteredClaims {
	now := time.Now()
	return jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   subject,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
		NotBefore: jwt.NewNumericDate(now),
	}
}

// signedClaims signs claims with the same key the Tokens under test verifies with, which is
// the only way to build a token whose signature is valid but whose claims are wrong.
func signedClaims(t *testing.T, tokens *Tokens, claims Claims) (string, error) {
	t.Helper()

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(tokens.secret)
}
