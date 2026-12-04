// Package config reads application settings: command line flags, environment
// variables and the .env file.
//
// Value precedence: flag > environment variable > .env > default. Database names are
// not part of this package — the azerothcore connection appears in a later stage.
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
)

// Default settings: without .env and environment variables we listen on localhost only.
const (
	DefaultEnvFile = ".env"
	DefaultHost    = "127.0.0.1"
	DefaultPort    = 8080
	DefaultDev     = false
)

// Environment variable names (and, correspondingly, .env keys).
const (
	EnvHost      = "API_HOST"
	EnvPort      = "API_PORT"
	EnvLogFormat = "API_LOG_FORMAT"
	EnvDev       = "API_DEV"
)

// LogFormat is the access log format: human readable text or machine readable json.
type LogFormat string

const (
	LogText LogFormat = "text"
	LogJSON LogFormat = "json"
)

// DefaultLogFormat is the default format; json comes later with centralized logging.
const DefaultLogFormat = LogText

// Config holds the HTTP server settings.
type Config struct {
	Host      string    // IP or hostname we listen on
	Port      int       // TCP port
	LogFormat LogFormat // log format
	Dev       bool      // development mode: verbose gin logs and debug level
}

// Addr is the address for http.Server in a form net.Listen understands.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Overrides holds command line flag values. An empty field means "flag not set".
type Overrides struct {
	Host string
	Port int
}

// Resolve reads .env (required when envFileSet, i.e. the --env-file flag was given
// explicitly), then environment variables and finally applies flags. All validation
// errors are collected together.
func Resolve(envFile string, envFileSet bool, o Overrides) (*Config, error) {
	if err := readDotEnv(envFile, envFileSet); err != nil {
		return nil, err
	}

	cfg, problems := fromEnv()
	problems = append(problems, o.applyTo(cfg)...)
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "\n  "))
	}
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
				return fmt.Errorf("читаю %s: файл не найден", path)
			}
			return nil
		}
		return fmt.Errorf("читаю %s: %w", path, err)
	}
	return nil
}

// fromEnv reads environment variables on top of the default values.
func fromEnv() (*Config, []string) {
	cfg := &Config{
		Host:      DefaultHost,
		Port:      DefaultPort,
		LogFormat: DefaultLogFormat,
		Dev:       DefaultDev,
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
			problems = append(problems, fmt.Sprintf("%s=%q: нужен целый порт, например 8080", EnvPort, v))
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
			problems = append(problems, fmt.Sprintf("%s=%q, доступны: %s, %s",
				EnvLogFormat, v, LogText, LogJSON))
		}
	}

	if v, ok := os.LookupEnv(EnvDev); ok {
		dev, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s=%q, нужны true или false", EnvDev, v))
		} else {
			cfg.Dev = dev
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
		return fmt.Errorf("пустой — укажи IP или хостнейм, например 127.0.0.1")
	}
	if strings.ContainsAny(v, " \t") {
		return fmt.Errorf("%q — пробелы в адресе недопустимы", v)
	}
	if _, err := netip.ParseAddr(v); err == nil {
		return nil
	}
	if strings.ContainsAny(v, ":[]/%@") {
		return fmt.Errorf("%q — похож на адрес с портом; укажи IP или хостнейм, а порт отдельно", v)
	}
	if !isHostname(v) {
		return fmt.Errorf("%q — нужен IP (127.0.0.1, ::1) или хостнейм (localhost, api.local)", v)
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
		return fmt.Errorf("%d — порт вне диапазона 1-65535", port)
	}
	return nil
}

func errInvalidValue(name, v string) error {
	return fmt.Errorf("%s=%q — значение не подошло", name, v)
}
