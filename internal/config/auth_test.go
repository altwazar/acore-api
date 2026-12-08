package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAuthDefaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.True(t, cfg.Auth.Enabled, "authorization is on unless it is switched off deliberately")
	require.Equal(t, testSecret, cfg.Auth.Secret)
	require.Equal(t, DefaultAuthIssuer, cfg.Auth.Issuer)
	require.Equal(t, DefaultAuthTokenTTL, cfg.Auth.TokenTTL)
	require.Equal(t, int32(-1), cfg.Auth.RealmID, "-1 means every realm, the shape a single-realm server grants with")
	require.Equal(t, DefaultAuthLoginRate, cfg.Auth.LoginRate)
	require.Nil(t, cfg.TrustedProxies, "no proxy is trusted by default")
}

func TestAuthSecretRequired(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvAuthSecret, "")

	_, err := Resolve("", false, Overrides{})
	require.ErrorContains(t, err, EnvAuthSecret)
	require.ErrorContains(t, err, "openssl rand", "the error says how to get a key")

	// A key that is too short is a startup error while authorization is on...
	t.Setenv(EnvAuthSecret, "short")
	_, err = Resolve("", false, Overrides{})
	require.ErrorContains(t, err, EnvAuthSecret)

	// ... and is harmless when it is off: there is no token to sign, and a development run
	// should not be forced to invent one.
	t.Setenv(EnvAuthEnabled, "false")
	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.False(t, cfg.Auth.Enabled)
	require.Equal(t, "short", cfg.Auth.Secret)
}

func TestAuthValues(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvAuthEnabled, "false")
	t.Setenv(EnvAuthIssuer, "acore-web")
	t.Setenv(EnvAuthTokenTTL, "45m")
	t.Setenv(EnvAuthRealmID, "1")
	t.Setenv(EnvAuthLoginRate, "5-h")

	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, AuthConfig{
		Enabled:   false,
		Secret:    testSecret,
		Issuer:    "acore-web",
		TokenTTL:  45 * time.Minute,
		RealmID:   1,
		LoginRate: "5-H",
	}, cfg.Auth, "the rate is upper-cased: limiter reads the period letter upper case")
}

func TestAuthInvalidValues(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvAuthEnabled, "maybe")
	t.Setenv(EnvAuthIssuer, "acore api")
	t.Setenv(EnvAuthTokenTTL, "45")
	t.Setenv(EnvAuthRealmID, "first")
	t.Setenv(EnvAuthLoginRate, "10 per minute")

	_, err := Resolve("", false, Overrides{})
	require.Error(t, err)
	for _, name := range []string{EnvAuthEnabled, EnvAuthIssuer, EnvAuthTokenTTL, EnvAuthRealmID, EnvAuthLoginRate} {
		require.Contains(t, err.Error(), name, "the error must name the variable %s", name)
	}
}

// TestAuthTokenTTLOutOfRange checks the two ends of the usable lifetime: a token that dies
// while the front end is being used, and one that outlives any reasonable patience for a
// credential that cannot be revoked.
func TestAuthTokenTTLOutOfRange(t *testing.T) {
	for _, ttl := range []string{"30s", "26h"} {
		clearEnv(t)
		t.Setenv(EnvAuthTokenTTL, ttl)

		_, err := Resolve("", false, Overrides{})
		require.ErrorContains(t, err, EnvAuthTokenTTL, "ttl %s must be rejected", ttl)
	}
}

func TestLoginRateShapes(t *testing.T) {
	for _, rate := range []string{"1-S", "10-M", "500-H", "2-D", "10-m"} {
		require.NoError(t, validateLoginRate(rate), "rate %q must be accepted", rate)
	}
	for _, rate := range []string{"", "10", "0-M", "-M", "ten-M", "10-X", "10-Minutes", "10-M-2"} {
		require.Error(t, validateLoginRate(rate), "rate %q must be rejected", rate)
	}
}

func TestTrustedProxies(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvTrustedProxies, "127.0.0.1, 10.0.0.0/8\n::1")

	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, []string{"127.0.0.1", "10.0.0.0/8", "::1"}, cfg.TrustedProxies)
}

func TestTrustedProxiesInvalid(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvTrustedProxies, "127.0.0.1, proxy.internal, 10.0.0.0/40")

	_, err := Resolve("", false, Overrides{})
	require.ErrorContains(t, err, EnvTrustedProxies)
	require.ErrorContains(t, err, "proxy.internal", "the error names the value that is wrong")
}
