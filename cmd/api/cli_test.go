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

	require.Contains(t, out, "acore-api — REST API поверх баз WotLK-сервера на AzerothCore")
	require.Contains(t, out, "GET /healthz")
	require.Contains(t, out, "api [options]", "the usage line names the binary")
	for _, flagName := range []string{"--host", "--port", "--env-file", "--version", "--db-host", "--db-port", "--db-user"} {
		require.Contains(t, out, flagName, "--help must list the flag %s", flagName)
	}
	for _, name := range []string{"API_HOST", "API_PORT", "API_LOG_FORMAT", "API_DEV", "DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD"} {
		require.Contains(t, out, name, "--help must mention the variable %s", name)
	}
	require.Empty(t, errOut, "help goes to stdout")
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
	require.ErrorContains(t, err, "вне диапазона")

	_, _, err = runCLI("--host", "127.0.0.1:8080")
	require.ErrorContains(t, err, "--host")

	_, _, err = runCLI("--db-port", "70000")
	require.ErrorContains(t, err, "--db-port")
}

func TestMissingEnvFileWhenNamed(t *testing.T) {
	_, _, err := runCLI("--env-file", "/no/such/.env")
	require.ErrorContains(t, err, "файл не найден")
}
