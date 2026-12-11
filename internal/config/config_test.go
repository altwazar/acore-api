package config

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// clearEnv resets the settings for the duration of a test: without it the real
// environment interferes with checking the default values. The DB_* variables get a
// valid baseline instead of being removed: the database is mandatory, so tests about the
// HTTP settings need it to reach the point where they check the listener address. The same
// holds for API_AUTH_SECRET: authorization is on by default, so a test that wants to look at
// anything else needs a key that passes.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{EnvHost, EnvPort, EnvLogFormat, EnvDev, EnvDefaultLocale, EnvTrustedProxies} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	for _, name := range []string{EnvAuthEnabled, EnvAuthIssuer, EnvAuthTokenTTL, EnvAuthRealmID, EnvAuthLoginRate} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	setDBEnv(t, "127.0.0.1", 3307, "tester", "s3cret")
	t.Setenv(EnvAuthSecret, testSecret)
}

// testSecret is a stand-in signing key of the tests: long enough to pass validation, its
// value means nothing.
const testSecret = "0123456789abcdef0123456789abcdef-test-key"

// setDBEnv installs a database configuration through the environment.
func setDBEnv(t *testing.T, host string, port int, user, password string) {
	t.Helper()
	t.Setenv(EnvDBHost, host)
	t.Setenv(EnvDBPort, strconv.Itoa(port))
	t.Setenv(EnvDBUser, user)
	t.Setenv(EnvDBPassword, password)
}

// clearDBEnv removes the database variables so that a test can check what happens when
// they are missing.
func clearDBEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{EnvDBHost, EnvDBPort, EnvDBUser, EnvDBPassword} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
}

// writeDotEnv puts a .env file in a temporary directory and returns its path.
func writeDotEnv(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))
	return path
}

func TestResolveDefaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", cfg.Host)
	require.Equal(t, 8080, cfg.Port)
	require.Equal(t, LogText, cfg.LogFormat)
	require.False(t, cfg.Dev)
	require.Equal(t, "127.0.0.1:8080", cfg.Addr())
	require.Equal(t, DefaultLocale, cfg.DefaultLocale)
}

// The locale fallback is validated when the settings are read: a typo in .env stops
// the start instead of turning every request without ?locale= into a 400.
func TestDefaultLocale(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvDefaultLocale, "ruRU")
	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, "ruRU", cfg.DefaultLocale)

	t.Setenv(EnvDefaultLocale, "xxYY")
	_, err = Resolve("", false, Overrides{})
	require.ErrorContains(t, err, EnvDefaultLocale)
	require.ErrorContains(t, err, "xxYY")
}

func TestReadsDotEnv(t *testing.T) {
	clearEnv(t)

	path := writeDotEnv(t, "API_HOST=10.0.0.5\nAPI_PORT=9090\nAPI_LOG_FORMAT=json\nAPI_DEV=true\n")
	cfg, err := Resolve(path, false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, "10.0.0.5", cfg.Host)
	require.Equal(t, 9090, cfg.Port)
	require.Equal(t, LogJSON, cfg.LogFormat)
	require.True(t, cfg.Dev)
	require.Equal(t, "10.0.0.5:9090", cfg.Addr())
}

func TestEnvOverridesDotEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvHost, "10.0.0.9")
	t.Setenv(EnvPort, "9099")

	path := writeDotEnv(t, "API_HOST=10.0.0.5\nAPI_PORT=9090\n")
	cfg, err := Resolve(path, false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, "10.0.0.9", cfg.Host)
	require.Equal(t, 9099, cfg.Port)
}

func TestFlagsOverrideEnvAndDotEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvHost, "10.0.0.9")
	t.Setenv(EnvPort, "9099")

	path := writeDotEnv(t, "API_HOST=10.0.0.5\nAPI_PORT=9090\n")
	cfg, err := Resolve(path, true, Overrides{Host: "192.168.1.20", Port: 8123})
	require.NoError(t, err)
	require.Equal(t, "192.168.1.20", cfg.Host)
	require.Equal(t, 8123, cfg.Port)
}

func TestMissingDotEnv(t *testing.T) {
	clearEnv(t)

	missing := filepath.Join(t.TempDir(), ".env")

	// We silently fall back to the defaults when .env was not specified; when the file
	// is named explicitly (--env-file) it is an error.
	cfg, err := Resolve(missing, false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, DefaultHost, cfg.Host)

	_, err = Resolve(missing, true, Overrides{})
	require.ErrorContains(t, err, "file not found")
	require.ErrorContains(t, err, missing)
}

func TestBrokenDotEnv(t *testing.T) {
	clearEnv(t)

	path := writeDotEnv(t, "API_HOST\n= = =\n")
	_, err := Resolve(path, true, Overrides{})
	require.ErrorContains(t, err, "reading")
}

func TestValidHosts(t *testing.T) {
	for _, host := range []string{
		"127.0.0.1", "0.0.0.0", "localhost", "api.local", "acore-api.internal",
		"::1", "2001:db8::1",
	} {
		require.NoError(t, validateHost(host), "host %q must be accepted", host)
	}
}

func TestInvalidHosts(t *testing.T) {
	for _, host := range []string{
		"", "   ", "127.0.0.1:8080", "[::1]:8080", "http://127.0.0.1", "local host",
		"a..b", "-api", "api-", "user@127.0.0.1", "127.0.0.1/path",
	} {
		require.Error(t, validateHost(host), "host %q must be rejected", host)
	}
}

func TestIPv6Addr(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvHost, "::1")

	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, "[::1]:8080", cfg.Addr())
}

func TestInvalidValuesAreReported(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvHost, "")
	t.Setenv(EnvPort, "abc")
	t.Setenv(EnvLogFormat, "yaml")
	t.Setenv(EnvDev, "maybe")

	_, err := Resolve("", false, Overrides{})
	require.Error(t, err)
	for _, name := range []string{EnvHost, EnvPort, EnvLogFormat, EnvDev} {
		require.Contains(t, err.Error(), name, "the error must name the variable %s", name)
	}
}

func TestPortOutOfRange(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvPort, "70000")

	_, err := Resolve("", false, Overrides{})
	require.ErrorContains(t, err, "out of range")
}

func TestInvalidFlagsNotApplied(t *testing.T) {
	clearEnv(t)

	_, err := Resolve("", false, Overrides{Host: "local host"})
	require.ErrorContains(t, err, "--host")

	_, err = Resolve("", false, Overrides{Port: -1})
	require.ErrorContains(t, err, "--port")
}
