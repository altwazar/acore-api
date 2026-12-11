// Package config reads application settings: command line flags, environment
// variables and the .env file.
//
// Value precedence: flag > environment variable > .env > default. The database schema
// names are not settings: they are canonical for azerothcore and live in the db package.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"github.com/altwazar/acore-api/internal/catalog"
)

// Default settings: without .env and environment variables we listen on localhost only.
const (
	DefaultEnvFile = ".env"
	DefaultHost    = "127.0.0.1"
	DefaultPort    = 8080
	DefaultDev     = false

	// DefaultLocale is enUS: the base columns of the acore_* tables, not a *_locale table.
	DefaultLocale = "enUS"
)

// Environment variable names (and, correspondingly, .env keys).
const (
	EnvHost          = "API_HOST"
	EnvPort          = "API_PORT"
	EnvLogFormat     = "API_LOG_FORMAT"
	EnvDev           = "API_DEV"
	EnvDefaultLocale = "API_DEFAULT_LOCALE"
)

// LogFormat is the access log format: human readable text or machine readable json.
type LogFormat string

const (
	LogText LogFormat = "text"
	LogJSON LogFormat = "json"
)

// DefaultLogFormat is the default format; json comes later with centralized logging.
const DefaultLogFormat = LogText

// Config holds the HTTP server settings and the database connection.
type Config struct {
	Host          string    // IP or hostname we listen on
	Port          int       // TCP port
	LogFormat     LogFormat // log format
	Dev           bool      // development mode: verbose gin logs and debug level
	DefaultLocale string    // ?locale= fallback, validated against catalog.Locales

	// TrustedProxies are the addresses whose X-Forwarded-For may be believed; empty means
	// that the connection address is the client address. It decides what the login throttle
	// counts as one client.
	TrustedProxies []string

	Auth AuthConfig // the authorization layer (API_AUTH_*)
	DB   DBConfig   // azerothcore MySQL server
}

// Addr is the address for http.Server in a form net.Listen understands.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Overrides holds command line flag values. An empty field (zero for the port) means
// "flag not set". There is no database password field — see EnvDBPassword.
type Overrides struct {
	Host   string
	Port   int
	DBHost string
	DBPort int
	DBUser string
}

// Resolve reads .env (required when envFileSet, i.e. the --env-file flag was given
// explicitly), then environment variables and finally applies flags. All validation
// errors are collected together.
func Resolve(envFile string, envFileSet bool, o Overrides) (*Config, error) {
	if err := readDotEnv(envFile, envFileSet); err != nil {
		return nil, err
	}

	cfg, problems := fromEnv()
	proxies, proxyProblems := proxiesFromEnv()
	problems = append(problems, proxyProblems...)
	auth, authProblems := authFromEnv()
	problems = append(problems, authProblems...)
	db, dbProblems := dbFromEnv()
	problems = append(problems, dbProblems...)
	problems = append(problems, o.applyTo(cfg)...)
	problems = append(problems, o.applyDBTo(&db)...)
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "\n  "))
	}
	cfg.TrustedProxies = proxies
	cfg.Auth = auth
	cfg.DB = db
	return cfg, nil
}

// readDotEnv loads .env without overriding environment variables that are already set.
func readDotEnv(path string, required bool) error {
	if path == "" {
		path = DefaultEnvFile
	}
	if err := godotenv.Load(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if required {
				return fmt.Errorf("reading %s: file not found", path)
			}
			return nil
		}
		return fmt.Errorf("reading %s: %w", path, err)
	}
	return nil
}

// fromEnv reads environment variables on top of the default values.
func fromEnv() (*Config, []string) {
	cfg := &Config{
		Host:          DefaultHost,
		Port:          DefaultPort,
		LogFormat:     DefaultLogFormat,
		Dev:           DefaultDev,
		DefaultLocale: DefaultLocale,
	}
	var problems []string

	if v, ok := os.LookupEnv(EnvHost); ok {
		host := strings.TrimSpace(v)
		if err := validateHost(host); err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: %v", EnvHost, v, err))
		} else {
			cfg.Host = host
		}
	}

	if v, ok := os.LookupEnv(EnvPort); ok {
		port, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: expected a whole port, for example 8080", EnvPort, v))
		} else if err := validatePort(port); err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q: %v", EnvPort, v, err))
		} else {
			cfg.Port = port
		}
	}

	if v, ok := os.LookupEnv(EnvLogFormat); ok {
		format := LogFormat(strings.ToLower(strings.TrimSpace(v)))
		switch format {
		case LogText, LogJSON:
			cfg.LogFormat = format
		default:
			problems = append(problems, fmt.Sprintf("%s=%q, available: %s, %s",
				EnvLogFormat, v, LogText, LogJSON))
		}
	}

	if v, ok := os.LookupEnv(EnvDev); ok {
		dev, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q, expected true or false", EnvDev, v))
		} else {
			cfg.Dev = dev
		}
	}

	if v, ok := os.LookupEnv(EnvDefaultLocale); ok {
		locale := strings.TrimSpace(v)
		if !catalog.IsLocale(locale) {
			problems = append(problems, fmt.Sprintf("%s=%q, available: %s",
				EnvDefaultLocale, v, strings.Join(catalog.Locales, " ")))
		} else {
			cfg.DefaultLocale = locale
		}
	}

	return cfg, problems
}

// applyTo overrides config values with flags; an invalid flag value is not applied.
func (o Overrides) applyTo(cfg *Config) []string {
	var problems []string

	if o.Host != "" {
		if err := validateHost(o.Host); err != nil {
			problems = append(problems, fmt.Sprintf("--host=%q: %v", o.Host, err))
		} else {
			cfg.Host = strings.TrimSpace(o.Host)
		}
	}

	// Port 0 means "flag not set": a real port 0 is invalid anyway.
	if o.Port != 0 {
		if err := validatePort(o.Port); err != nil {
			problems = append(problems, fmt.Sprintf("--port=%d: %v", o.Port, err))
		} else {
			cfg.Port = o.Port
		}
	}

	return problems
}

// validateHost checks an IP address or a hostname. A port is not allowed here: it is
// configured separately. IPv6 with a zone such as fe80::1%eth0 is unsupported — a plain
// address is usually enough.
func validateHost(v string) error {
	v = strings.TrimSpace(v)
	if v == "" {
		return fmt.Errorf("empty — give an IP or a hostname, for example 127.0.0.1")
	}
	if strings.ContainsAny(v, " \t") {
		return fmt.Errorf("%q: spaces are not allowed in an address", v)
	}
	if _, err := netip.ParseAddr(v); err == nil {
		return nil
	}
	if strings.ContainsAny(v, ":[]/%@") {
		return fmt.Errorf("%q: looks like an address with a port; give the IP or hostname and the port separately", v)
	}
	if !isHostname(v) {
		return fmt.Errorf("%q: expected an IP (127.0.0.1, ::1) or a hostname (localhost, api.local)", v)
	}
	return nil
}

func isHostname(v string) bool {
	if len(v) > 253 {
		return false
	}
	for _, label := range strings.Split(v, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if !isAlnum(label[0]) || !isAlnum(label[len(label)-1]) {
			return false
		}
		for i := 1; i < len(label)-1; i++ {
			if c := label[i]; !isAlnum(c) && c != '-' && c != '_' {
				return false
			}
		}
	}
	return true
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func validatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%d: port out of range 1-65535", port)
	}
	return nil
}
