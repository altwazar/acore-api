package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// Environment variable names of the azerothcore database connection (and the
// corresponding .env keys). There is deliberately no DB_PASSWORD flag: a command line
// value would be readable in ps output and in shell history, so the password only comes
// from the environment or .env.
const (
	EnvDBHost     = "DB_HOST"
	EnvDBPort     = "DB_PORT"
	EnvDBUser     = "DB_USER"
	EnvDBPassword = "DB_PASSWORD"
)

// DefaultDBPort is the standard MySQL port. The host and the user have no default on
// purpose: an unconfigured database must stop the process with a readable error instead
// of silently pointing it at the wrong server.
const DefaultDBPort = 3306

// DSNParams are used by every connection: utf8mb4 for WotLK text, time parsing and
// timeouts so that a hanging MySQL cannot block the process. The connect timeout is
// short because the readiness check uses the same pool.
const DSNParams = "charset=utf8mb4&parseTime=true&timeout=5s&readTimeout=15s&writeTimeout=15s"

// DBConfig is the connection to the MySQL server of an azerothcore instance. The five
// schema names are not configurable here: they are canonical and live in the db package.
type DBConfig struct {
	Host     string // MySQL host: IP or hostname
	Port     int    // MySQL TCP port
	User     string // database user
	Password string // user password
}

// Addr is host:port for logs and error messages; unlike DSN it never carries a password.
func (d DBConfig) Addr() string {
	return net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
}

// DSN is the go-sql-driver/mysql connection string. It has no database name on purpose:
// one pool serves all five schemas, so every query names the schema itself
// (acore_characters.characters).
//
// The driver takes the password verbatim, so a password with '@', '/' or '?' would break
// the DSN syntax; such passwords are better avoided.
func (d DBConfig) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s)/?%s", d.User, d.Password, d.Addr(), DSNParams)
}

// String is what fmt and slog see: the password stays hidden.
func (d DBConfig) String() string {
	return fmt.Sprintf("mysql://%s@%s", d.User, d.Addr())
}

// dbFromEnv reads the DB_* variables on top of the defaults and returns the validation
// problems. The host, the user and the password are mandatory: without them the API has
// nothing to read, and guessing a server risks reading the wrong database.
func dbFromEnv() (DBConfig, []string) {
	db := DBConfig{Port: DefaultDBPort}
	var problems []string

	if v, ok := os.LookupEnv(EnvDBHost); ok {
		host := strings.TrimSpace(v)
		if err := validateHost(host); err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: %v", EnvDBHost, v, err))
		} else {
			db.Host = host
		}
	} else {
		problems = append(problems, fmt.Sprintf(
			"%s is not set — give the address of the MySQL server (local test database: make testdb)", EnvDBHost))
	}

	if v, ok := os.LookupEnv(EnvDBPort); ok {
		port, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: expected a whole port, for example 3306", EnvDBPort, v))
		} else if err := validatePort(port); err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: %v", EnvDBPort, v, err))
		} else {
			db.Port = port
		}
	}

	if v, ok := os.LookupEnv(EnvDBUser); ok {
		user := strings.TrimSpace(v)
		if user == "" {
			problems = append(problems, fmt.Sprintf("%s is empty — give the MySQL user", EnvDBUser))
		} else {
			db.User = user
		}
	} else {
		problems = append(problems, fmt.Sprintf("%s is not set — give the MySQL user", EnvDBUser))
	}

	if v, ok := os.LookupEnv(EnvDBPassword); ok {
		if v == "" {
			problems = append(problems, fmt.Sprintf("%s is empty — set the password in the environment or in .env", EnvDBPassword))
		} else {
			db.Password = v
		}
	} else {
		problems = append(problems, fmt.Sprintf(
			"%s is not set — the password is read from the environment or .env only (there is deliberately no flag)", EnvDBPassword))
	}

	return db, problems
}

// applyDBTo overrides the database settings with command line flags; an invalid flag
// value is reported and not applied. There is no password flag, see EnvDBPassword.
func (o Overrides) applyDBTo(db *DBConfig) []string {
	var problems []string

	if o.DBHost != "" {
		if err := validateHost(o.DBHost); err != nil {
			problems = append(problems, fmt.Sprintf("--db-host=%q: %v", o.DBHost, err))
		} else {
			db.Host = strings.TrimSpace(o.DBHost)
		}
	}

	// Port 0 means "flag not set": a real port 0 is invalid anyway.
	if o.DBPort != 0 {
		if err := validatePort(o.DBPort); err != nil {
			problems = append(problems, fmt.Sprintf("--db-port=%d: %v", o.DBPort, err))
		} else {
			db.Port = o.DBPort
		}
	}

	if o.DBUser != "" {
		db.User = o.DBUser
	}

	return problems
}
