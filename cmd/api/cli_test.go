package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// runCLI feeds os.Args shaped arguments (with the program name) to the command.
func runCLI(args ...string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), append([]string{"api"}, args...), &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func TestHelpDescribesProjectAndOptions(t *testing.T) {
	out, errOut, err := runCLI("--help")
	require.NoError(t, err)

	require.Contains(t, out, "acore-api — a REST API over the databases of an AzerothCore WotLK server")
	require.Contains(t, out, "GET /healthz")
	require.Contains(t, out, "api [options]", "the usage line names the binary")
	for _, flagName := range []string{"--host", "--port", "--env-file", "--version", "--db-host", "--db-port", "--db-user"} {
		require.Contains(t, out, flagName, "--help must list the flag %s", flagName)
	}
	for _, name := range []string{
		"API_HOST", "API_PORT", "API_LOG_FORMAT", "API_DEV",
		"API_DEFAULT_LOCALE", "API_TRUSTED_PROXIES",
		"API_AUTH_ENABLED", "API_AUTH_SECRET", "API_AUTH_TOKEN_TTL", "API_AUTH_ISSUER",
		"API_AUTH_REALM_ID", "API_AUTH_LOGIN_RATE",
		"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD",
	} {
		require.Contains(t, out, name, "--help must mention the variable %s", name)
	}
	require.Contains(t, out, "POST /api/v1/auth/token", "the login route is the entry point of the API")
	require.Contains(t, out, "Authorization: Bearer", "the help has to say how a token is sent")
	require.Empty(t, errOut, "help goes to stdout")
}

// The token key is a secret like the database password, so it has no flag: a flag value is
// visible in ps output and in shell history. --help is the place to state that.
func TestSecretsHaveNoCommandLineFlag(t *testing.T) {
	out, errOut, err := runCLI("--auth-secret", "0123456789abcdef0123456789abcdef")
	require.Error(t, err)
	require.Contains(t, errOut, "not defined")
	require.NotContains(t, out, "--auth-secret")
	require.Contains(t, out, "API_AUTH_SECRET", "the key is set through the environment only")
}

func TestVersion(t *testing.T) {
	out, errOut, err := runCLI("--version")
	require.NoError(t, err)
	require.Contains(t, out, "api version "+version)
	require.Empty(t, errOut)
}

func TestUnknownFlag(t *testing.T) {
	out, errOut, err := runCLI("--nope")
	require.Error(t, err)
	require.Contains(t, errOut, "not defined")
	require.Contains(t, errOut, "Incorrect Usage")
	require.Contains(t, out, "GLOBAL OPTIONS", "a usage error repeats the help")
}

func TestInvalidFlagValueStopsBeforeListen(t *testing.T) {
	_, _, err := runCLI("--port", "70000")
	require.ErrorContains(t, err, "out of range")

	_, _, err = runCLI("--host", "127.0.0.1:8080")
	require.ErrorContains(t, err, "--host")

	_, _, err = runCLI("--db-port", "70000")
	require.ErrorContains(t, err, "--db-port")
}

func TestMissingEnvFileWhenNamed(t *testing.T) {
	_, _, err := runCLI("--env-file", "/no/such/.env")
	require.ErrorContains(t, err, "file not found")
}
