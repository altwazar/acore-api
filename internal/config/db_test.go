package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDBDefaults(t *testing.T) {
	clearEnv(t)
	clearDBEnv(t)
	t.Setenv(EnvDBHost, "db.internal")
	t.Setenv(EnvDBUser, "acore")
	t.Setenv(EnvDBPassword, "secret")

	cfg, err := Resolve("", false, Overrides{})
	require.NoError(t, err)
	require.Equal(t, "db.internal", cfg.DB.Host)
	require.Equal(t, DefaultDBPort, cfg.DB.Port, "the port falls back to the standard MySQL port")
	require.Equal(t, "acore", cfg.DB.User)
	require.Equal(t, "secret", cfg.DB.Password)
	require.Equal(t, "db.internal:3306", cfg.DB.Addr())
}

func TestDBDotEnvAndPrecedence(t *testing.T) {
	clearEnv(t)
	clearDBEnv(t)

	path := writeDotEnv(t, "DB_HOST=from-dot-env\nDB_PORT=3307\nDB_USER=dot\nDB_PASSWORD=dotpass\n")
	cfg, err := Resolve(path, true, Overrides{})
	require.NoError(t, err)
	require.Equal(t, DBConfig{Host: "from-dot-env", Port: 3307, User: "dot", Password: "dotpass"}, cfg.DB)

	// The environment wins over .env...
	t.Setenv(EnvDBHost, "from-env")
	t.Setenv(EnvDBPassword, "envpass")
	cfg, err = Resolve(path, true, Overrides{})
	require.NoError(t, err)
	require.Equal(t, "from-env", cfg.DB.Host)
	require.Equal(t, "envpass", cfg.DB.Password)
	require.Equal(t, "dot", cfg.DB.User, "a variable that is not set keeps the .env value")

	// ... and the flag wins over both.
	cfg, err = Resolve(path, true, Overrides{DBHost: "10.0.0.8", DBPort: 3308, DBUser: "flaguser"})
	require.NoError(t, err)
	require.Equal(t, "10.0.0.8", cfg.DB.Host)
	require.Equal(t, 3308, cfg.DB.Port)
	require.Equal(t, "flaguser", cfg.DB.User)
	require.Equal(t, "envpass", cfg.DB.Password, "the password has no flag")
}

func TestDSN(t *testing.T) {
	db := DBConfig{Host: "127.0.0.1", Port: 3307, User: "acore", Password: "acore"}

	dsn := db.DSN()
	require.Equal(t, "acore:acore@tcp(127.0.0.1:3307)/?"+DSNParams, dsn)
	require.NotContains(t, dsn, "dbname=", "one pool serves five schemas, queries name the schema")

	// The pool must reach all five schemas, so the DSN must not select one of them.
	require.Contains(t, dsn, "charset=utf8mb4")
	require.Contains(t, dsn, "timeout=5s")
}

func TestDSNWithoutPassword(t *testing.T) {
	db := DBConfig{Host: "mysql", Port: 3306, User: "api"}
	require.Equal(t, "api:@tcp(mysql:3306)/?"+DSNParams, db.DSN())
}

func TestStringHidesPassword(t *testing.T) {
	db := DBConfig{Host: "127.0.0.1", Port: 3307, User: "acore", Password: "sup3r"}
	require.Equal(t, "mysql://acore@127.0.0.1:3307", db.String())
	require.NotContains(t, db.String(), "sup3r")
	require.Contains(t, db.DSN(), "sup3r")
}

func TestDBMissingVariablesAreReported(t *testing.T) {
	clearEnv(t)
	clearDBEnv(t)

	_, err := Resolve("", false, Overrides{})
	require.Error(t, err)
	for _, name := range []string{EnvDBHost, EnvDBUser, EnvDBPassword} {
		require.Contains(t, err.Error(), name, "the error must name the variable %s", name)
	}
	require.Contains(t, err.Error(), "make testdb", "the hint must say where to get a local database")
}

func TestDBInvalidValues(t *testing.T) {
	clearEnv(t)
	clearDBEnv(t)
	t.Setenv(EnvDBHost, "127.0.0.1:3306")
	t.Setenv(EnvDBPort, "abc")
	t.Setenv(EnvDBUser, "  ")
	t.Setenv(EnvDBPassword, "")

	_, err := Resolve("", false, Overrides{})
	require.Error(t, err)
	for _, name := range []string{EnvDBHost, EnvDBPort, EnvDBUser, EnvDBPassword} {
		require.Contains(t, err.Error(), name, "the error must name the variable %s", name)
	}
}

func TestDBPortOutOfRange(t *testing.T) {
	clearEnv(t)
	t.Setenv(EnvDBPort, "70000")

	_, err := Resolve("", false, Overrides{})
	require.ErrorContains(t, err, EnvDBPort)
	require.ErrorContains(t, err, "вне диапазона")
}

func TestDBInvalidFlagsNotApplied(t *testing.T) {
	clearEnv(t)

	_, err := Resolve("", false, Overrides{DBHost: "local host"})
	require.ErrorContains(t, err, "--db-host")

	_, err = Resolve("", false, Overrides{DBPort: -1})
	require.ErrorContains(t, err, "--db-port")
}
