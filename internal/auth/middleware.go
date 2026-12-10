package auth

import (
	"errors"
	"log/slog"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/altwazar/acore-api/internal/platform/httpx"
)

// principalKey is the gin context key the verified claims are stored under. It is
// unexported on purpose: the way to read the caller is Current, which keeps the stored type
// checked.
const principalKey = "auth.principal"

// The problem details of a refused token. The client reads them, so they are English; the
// middleware and the one route that re-reads a claim answer with the same wording.
const (
	noTokenDetail      = "A bearer token is required"
	expiredTokenDetail = "The token has expired, sign in again"
	badTokenDetail     = "The token was not accepted, sign in again"
)

// PublicRoutes names the routes that answer without a token. Everything else is protected:
// the list is an allowlist, so a new endpoint is closed by default and has to be named here
// to become public.
type PublicRoutes struct {
	// Paths are exact paths ("/healthz", the login route itself).
	Paths []string
	// Prefixes are path prefixes ("/api/v1/catalog/").
	Prefixes []string
}

// allows reports whether this path may be served without a token. The method is not part of
// the decision: a public path reached with the wrong method is answered by gin with 405, and
// there is nothing behind it to protect.
//
// The path is cleaned before it is compared. gin routes the raw path, so today
// /api/v1/catalog/../characters finds no route and answers 404; but the allowlist must not be
// the thing that depends on that. Reading it through path.Clean means a path that resolves to
// a protected route is never let through the middleware, whatever a router or a proxy in front
// of it decides to do with the dots. The public paths are static and clean already, so the
// cleaning costs nothing.
func (p PublicRoutes) allows(route string) bool {
	route = path.Clean(route)
	for _, exact := range p.Paths {
		if route == exact {
			return true
		}
	}
	for _, prefix := range p.Prefixes {
		if strings.HasPrefix(route, prefix) {
			return true
		}
	}
	return false
}

// RequireAuth is the middleware that demands a bearer token on every route that is not
// listed in public. A request without one, with a token signed by another secret, with
// another issuer, with a forged algorithm in its header or past its expiry is answered with
// 401 in problem+json and a WWW-Authenticate challenge, before a handler reads anything.
//
// The claims are put into the request context; Current reads them back.
func RequireAuth(tokens *Tokens, public PublicRoutes, logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		if public.allows(c.Request.URL.Path) {
			c.Next()
			return
		}

		raw, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			logger.Debug("нет токена", slog.String("path", c.Request.URL.Path))
			httpx.AbortUnauthorized(c, noTokenDetail)
			return
		}

		claims, err := tokens.Verify(raw)
		if err != nil {
			// The two cases are worth telling apart for the client: an expired token is
			// refreshed by logging in again, anything else means the token was not issued
			// by this API. The reason goes to the log in full, the client never learns why
			// the signature failed. Both answers carry error="invalid_token": a token was
			// sent, and it is the token that is the problem.
			if errors.Is(err, jwt.ErrTokenExpired) || errors.Is(err, jwt.ErrTokenNotValidYet) {
				logger.Debug("просроченный токен", slog.String("path", c.Request.URL.Path), slog.Any("ошибка", err))
				httpx.AbortInvalidToken(c, expiredTokenDetail)
				return
			}
			logger.Warn("токен не принят", slog.String("path", c.Request.URL.Path), slog.Any("ошибка", err))
			httpx.AbortInvalidToken(c, badTokenDetail)
			return
		}

		if _, err := claims.AccountID(); err != nil {
			logger.Warn("токен без идентификатора аккаунта", slog.String("path", c.Request.URL.Path))
			httpx.AbortInvalidToken(c, badTokenDetail)
			return
		}

		c.Set(principalKey, claims)
		c.Next()
	}
}

// bearerToken reads the token out of an Authorization header. The scheme name is
// case-insensitive (RFC 7235), the value is not trimmed of anything but the surrounding
// spaces - a JWT has no spaces inside it, so a value with one was typed wrong.
func bearerToken(header string) (string, bool) {
	scheme, rest, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, TokenType) {
		return "", false
	}
	token := strings.TrimSpace(rest)
	if token == "" || strings.ContainsAny(token, " \t") {
		return "", false
	}
	return token, true
}

// Current returns the claims RequireAuth verified for this request, or false when the route
// was mounted without the middleware.
func Current(c *gin.Context) (*Claims, bool) {
	value, exists := c.Get(principalKey)
	if !exists {
		return nil, false
	}
	claims, ok := value.(*Claims)
	return claims, ok
}
