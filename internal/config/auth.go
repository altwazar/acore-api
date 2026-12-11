package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment variable names of the authorization layer (and the corresponding .env keys).
// There is deliberately no flag for the token secret: like DB_PASSWORD it would be readable
// in ps output and in shell history, so the secret comes from the environment or .env only.
const (
	EnvAuthEnabled   = "API_AUTH_ENABLED"
	EnvAuthSecret    = "API_AUTH_SECRET"
	EnvAuthIssuer    = "API_AUTH_ISSUER"
	EnvAuthTokenTTL  = "API_AUTH_TOKEN_TTL"
	EnvAuthRealmID   = "API_AUTH_REALM_ID"
	EnvAuthLoginRate = "API_AUTH_LOGIN_RATE"
)

// Defaults. Authorization is on by default: an API over a game database is not something to
// bring up open and close later. A local development run turns it off with
// API_AUTH_ENABLED=false, which is also what the endpoint tests do.
const (
	DefaultAuthEnabled = true

	// DefaultAuthTokenTTL is short on purpose: there is no way to revoke a token before it
	// expires, so the expiry is the only moment a revoked account stops working.
	DefaultAuthTokenTTL = time.Hour

	// DefaultAuthIssuer names this API in the iss claim of every token, and the same value is
	// demanded when a token is checked.
	DefaultAuthIssuer = "acore-api"

	// DefaultAuthRealmID is the realm whose account_access grant counts. -1 is "every realm",
	// which is how a single-realm server grants its admins (discovery/endpoint/api/v1/auth/README.md); the
	// queries always accept -1 as well, so this value only adds one more realm to read.
	DefaultAuthRealmID = int32(-1)

	// DefaultAuthLoginRate is limiter's short form: ten login attempts per minute, counted
	// per client address and per account name.
	DefaultAuthLoginRate = "10-M"

	// MinAuthSecretLength is the shortest API_AUTH_SECRET that starts the process.
	MinAuthSecretLength = 32
)

// AuthConfig is the authorization layer: whether it is on, the key that signs tokens, how
// long they live, which realm's security grant counts and how fast a client may try to log in.
type AuthConfig struct {
	Enabled   bool
	Secret    string
	Issuer    string
	TokenTTL  time.Duration
	RealmID   int32
	LoginRate string
}

// authFromEnv reads the auth settings on top of the defaults, collecting every problem
// instead of stopping at the first one (the same style as the rest of the package).
func authFromEnv() (AuthConfig, []string) {
	cfg := AuthConfig{
		Enabled:   DefaultAuthEnabled,
		Issuer:    DefaultAuthIssuer,
		TokenTTL:  DefaultAuthTokenTTL,
		RealmID:   DefaultAuthRealmID,
		LoginRate: DefaultAuthLoginRate,
	}
	var problems []string

	if v, ok := os.LookupEnv(EnvAuthEnabled); ok {
		enabled, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q, expected true or false", EnvAuthEnabled, v))
		} else {
			cfg.Enabled = enabled
		}
	}

	// The secret is not defaulted and not generated: a process that starts with a random key
	// would hand out tokens no other process (and none after a restart) can verify, and the
	// key would be lost with the process.
	if v, ok := os.LookupEnv(EnvAuthSecret); ok {
		cfg.Secret = v
	}
	if cfg.Secret == "" {
		if cfg.Enabled {
			problems = append(problems, fmt.Sprintf(
				"%s is required when authorization is on — generate a key, for example: openssl rand -base64 32", EnvAuthSecret))
		}
	} else if cfg.Enabled && len(cfg.Secret) < MinAuthSecretLength {
		problems = append(problems, fmt.Sprintf("%s: the key is shorter than %d bytes — a token signature is only as strong as the secret is hard to guess",
			EnvAuthSecret, MinAuthSecretLength))
	}

	if v, ok := os.LookupEnv(EnvAuthIssuer); ok {
		issuer := strings.TrimSpace(v)
		if issuer == "" || strings.ContainsAny(issuer, " \t") {
			problems = append(problems, fmt.Sprintf("%s=%q: expected one word without spaces, for example acore-api", EnvAuthIssuer, v))
		} else {
			cfg.Issuer = issuer
		}
	}

	if v, ok := os.LookupEnv(EnvAuthTokenTTL); ok {
		ttl, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: expected an interval such as 45m, 1h or 12h", EnvAuthTokenTTL, v))
		} else if err := validateTokenTTL(ttl); err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: %v", EnvAuthTokenTTL, v, err))
		} else {
			cfg.TokenTTL = ttl
		}
	}

	if v, ok := os.LookupEnv(EnvAuthRealmID); ok {
		realmID, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: expected a realm number or -1 (every realm)", EnvAuthRealmID, v))
		} else {
			cfg.RealmID = int32(realmID)
		}
	}

	if v, ok := os.LookupEnv(EnvAuthLoginRate); ok {
		rate := strings.ToUpper(strings.TrimSpace(v))
		if err := validateLoginRate(rate); err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: %v", EnvAuthLoginRate, v, err))
		} else {
			cfg.LoginRate = rate
		}
	}

	return cfg, problems
}

// validateTokenTTL keeps the lifetime inside a range that is usable: a minute would log the
// front end out while it is being used, a week is too long for a token that cannot be
// revoked.
func validateTokenTTL(ttl time.Duration) error {
	if ttl < time.Minute {
		return fmt.Errorf("no shorter than a minute, otherwise the client loses its token while working")
	}
	if ttl > 24*time.Hour {
		return fmt.Errorf("no longer than a day: a token cannot be revoked, you can only wait for it to expire")
	}
	return nil
}

// validateLoginRate checks limiter's short form "<limit>-<period>", where the period is S, M,
// H or D. A limit of 0 would refuse every login, so it is rejected here rather than at run
// time.
func validateLoginRate(v string) error {
	limit, period, ok := strings.Cut(v, "-")
	if !ok {
		return fmt.Errorf(`expected the "limit-period" format, for example 10-M`)
	}
	n, err := strconv.Atoi(limit)
	if err != nil || n < 1 {
		return fmt.Errorf("the limit must be a whole number above zero, for example 10-M")
	}
	if len(period) != 1 || !strings.Contains("SMHD", strings.ToUpper(period)) {
		return fmt.Errorf("the period is one letter: S (seconds), M (minutes), H (hours) or D (days)")
	}
	return nil
}
