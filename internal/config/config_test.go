package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// clearEnv снимает переменные API на время теста: иначе настройки из реального
// окружения мешают проверять значения по умолчанию.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{EnvHost, EnvPort, EnvLogFormat, EnvDev} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
}

// writeDotEnv кладёт .env во временный каталог и возвращает путь до него.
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

	// молча работаем по значениям по умолчанию, если .env не указывали;
	// если файл назван явно (--env-file) — это ошибка.
	cfg, err := Resolve(missing, false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, DefaultHost, cfg.Host)

	_, err = Resolve(missing, true, Overrides{})
	require.ErrorContains(t, err, "файл не найден")
	require.ErrorContains(t, err, missing)
}

func TestBrokenDotEnv(t *testing.T) {
	clearEnv(t)

	path := writeDotEnv(t, "API_HOST\n= = =\n")
	_, err := Resolve(path, true, Overrides{})
	require.ErrorContains(t, err, "читаю")
}

func TestValidHosts(t *testing.T) {
	for _, host := range []string{
		"127.0.0.1", "0.0.0.0", "localhost", "api.local", "acore-api.internal",
		"::1", "2001:db8::1",
	} {
		require.NoError(t, validateHost(host), "host %q должен подходить", host)
	}
}

func TestInvalidHosts(t *testing.T) {
	for _, host := range []string{
		"", "   ", "127.0.0.1:8080", "[::1]:8080", "http://127.0.0.1", "local host",
		"a..b", "-api", "api-", "user@127.0.0.1", "127.0.0.1/path",
	} {
		require.Error(t, validateHost(host), "host %q не должен подходить", host)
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
		require.Contains(t, err.Error(), name, "в ошибке должна быть названа переменная %s", name)
	}
}

func TestPortOutOfRange(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvPort, "70000")

	_, err := Resolve("", false, Overrides{})
	require.ErrorContains(t, err, "вне диапазона")
}

func TestInvalidFlagsNotApplied(t *testing.T) {
	clearEnv(t)

	_, err := Resolve("", false, Overrides{Host: "local host"})
	require.ErrorContains(t, err, "--host")

	_, err = Resolve("", false, Overrides{Port: -1})
	require.ErrorContains(t, err, "--port")
}
