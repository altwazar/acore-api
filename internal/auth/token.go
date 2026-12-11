package auth

import (
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TokenType is the authorization scheme named in the answers, in the Authorization header
// and in the WWW-Authenticate challenge.
const TokenType = "Bearer"

// signedAlgorithm is the only algorithm this API signs and accepts. HS256 is a keyed HMAC:
// the same secret issues and verifies a token, so there is no key distribution and no way
// to check a token without the secret.
const signedAlgorithm = "HS256"

// minSecretLength is the shortest API_AUTH_SECRET the process accepts. The strength of
// every token is the strength of this key, so a short or guessed secret is a startup error,
// not a warning; the secret itself comes from the environment or .env only, never from a
// command line flag (the same rule as DB_PASSWORD).
const minSecretLength = 32

// Claims is the payload of an access token. It repeats what acore_auth says about the
// account (id, name, security level, the bot rule) so that a request can be answered from
// the token alone; the values are copied at login, so a token keeps the state of the moment
// the login happened until it expires.
//
// There is no revocation list: a password change in the game, a ban or a locked account
// does not invalidate a token that was already issued. That is why the lifetime is short
// (API_AUTH_TOKEN_TTL, one hour by default).
type Claims struct {
	jwt.RegisteredClaims

	Username string `json:"username"`
	GMLevel  uint8  `json:"gmlevel"`
	IsBot    bool   `json:"isBot"`
}

// AccountID reads the subject claim back as the account id. The claim is a string because
// JWT defines sub as one; the subject of a token this API issued always parses.
func (c *Claims) AccountID() (uint32, error) {
	id, err := strconv.ParseUint(c.Subject, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("the token subject is not an account id: %q", c.Subject)
	}
	return uint32(id), nil
}

// Token is an issued token and the two moments its lifetime is bounded by - both echoed to
// the client, which needs expiresAt to know when to ask for a new one.
type Token struct {
	Value     string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// Tokens issues and verifies access tokens. It is safe for concurrent use: the secret is
// read-only after NewTokens.
type Tokens struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

// NewTokens checks the settings of the token layer. The issuer is written into every token
// and demanded on every request, so a token from another service signed with the same secret
// is not accepted.
func NewTokens(secret, issuer string, ttl time.Duration) (*Tokens, error) {
	if len(secret) < minSecretLength {
		return nil, fmt.Errorf("the token secret must be at least %d bytes (API_AUTH_SECRET)", minSecretLength)
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("the token lifetime must be a positive duration (API_AUTH_TOKEN_TTL)")
	}
	if issuer == "" {
		return nil, fmt.Errorf("the token issuer is not set (API_AUTH_ISSUER)")
	}
	return &Tokens{secret: []byte(secret), issuer: issuer, ttl: ttl}, nil
}

// Issue signs a token for an account. The security level and the bot flag travel inside the
// token, so the middleware can answer a request without touching the database; /auth/me
// still reads the row to report the current state.
func (t *Tokens) Issue(account Account, now time.Time) (*Token, error) {
	if now.IsZero() {
		now = time.Now()
	}
	expires := now.Add(t.ttl)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    t.issuer,
			Subject:   strconv.FormatUint(uint64(account.ID), 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
			NotBefore: jwt.NewNumericDate(now),
		},
		Username: account.Username,
		GMLevel:  account.GMLevel,
		IsBot:    account.IsBot,
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	if err != nil {
		return nil, fmt.Errorf("signing the token: %w", err)
	}
	return &Token{Value: signed, IssuedAt: now.UTC(), ExpiresAt: expires.UTC()}, nil
}

// Verify checks the signature, the algorithm, the issuer and the time window of a token and
// returns its claims. The key function rejects a token whose header names another algorithm:
// with a symmetric key a forged "alg" is the classic way to make a server trust a token it
// did not sign, and jwt.WithValidMethods is the same demand stated twice.
func (t *Tokens) Verify(value string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(value, &Claims{}, func(tok *jwt.Token) (any, error) {
		if _, ok := tok.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("expected the %s signature, the token names %v", signedAlgorithm, tok.Header["alg"])
		}
		return t.secret, nil
	}, jwt.WithValidMethods([]string{signedAlgorithm}), jwt.WithIssuer(t.issuer))
	if err != nil {
		return nil, err
	}

	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, fmt.Errorf("unexpected claim type in the token")
	}
	return claims, nil
}
