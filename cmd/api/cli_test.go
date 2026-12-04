package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHelpDescribesProjectAndOptions(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.NoError(t, run([]string{"--help"}, &stdout, &stderr))

	out := stdout.String()
	require.Contains(t, out, "acore-api — REST API поверх баз WotLK-сервера на AzerothCore")
	require.Contains(t, out, "GET /healthz")
	for _, flagName := range []string{"--host", "--port", "--env-file", "--version"} {
		require.Contains(t, out, flagName, "в выводе --help должен быть флаг %s", flagName)
	}
	for _, name := range []string{"API_HOST", "API_PORT", "API_LOG_FORMAT", "API_DEV"} {
		require.Contains(t, out, name, "в выводе --help должна быть переменная %s", name)
	}
	require.Empty(t, stderr.String(), "помощь пишется на stdout")
}

func TestVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.NoError(t, run([]string{"--version"}, &stdout, &stderr))
	require.Contains(t, stdout.String(), "acore-api "+version)
	require.Empty(t, stderr.String())
}

func TestUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := run([]string{"--nope"}, &stdout, &stderr)
	require.Error(t, err)
	require.Contains(t, err.Error(), "разбираю аргументы")
	require.Contains(t, stderr.String(), "not defined")
}

func TestInvalidFlagValueStopsBeforeListen(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := run([]string{"--port", "70000"}, &stdout, &stderr)
	require.ErrorContains(t, err, "вне диапазона")

	err = run([]string{"--host", "127.0.0.1:8080"}, &stdout, &stderr)
	require.ErrorContains(t, err, "--host")
}

func TestMissingEnvFileWhenNamed(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := run([]string{"--env-file", "/no/such/.env"}, &stdout, &stderr)
	require.ErrorContains(t, err, "файл не найден")
}
