// Package config читает настройки приложения: флаги командной строки, переменные
// окружения и файл .env.
//
// Приоритет значения: флаг > переменная окружения > .env > значение по умолчанию.
// Имен БД в этом пакете пока нет — подключение к azerothcore появится на следующем этапе.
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

// Настройки по умолчанию: без .env и переменных API слушаем только localhost.
const (
	DefaultEnvFile = ".env"
	DefaultHost    = "127.0.0.1"
	DefaultPort    = 8080
	DefaultDev     = false
)

// Имена переменных окружения (и, соответственно, ключей в .env).
const (
	EnvHost      = "API_HOST"
	EnvPort      = "API_PORT"
	EnvLogFormat = "API_LOG_FORMAT"
	EnvDev       = "API_DEV"
)

// LogFormat — формат access-лога: человекочитаемый text или машинный json.
type LogFormat string

const (
	LogText LogFormat = "text"
	LogJSON LogFormat = "json"
)

// DefaultLogFormat — формат по умолчанию; json подключим позже вместе с централизованным логом.
const DefaultLogFormat = LogText

// Config — настройки HTTP-сервера.
type Config struct {
	Host      string    // IP или хостнейм, на котором слушаем
	Port      int       // TCP-порт
	LogFormat LogFormat // формат логов
	Dev       bool      // режим разработки: подробные логи gin и debug-уровень
}

// Addr — адрес для http.Server в форме, которую понимает net.Listen.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Overrides — значения из флагов командной строки. Пустое поле означает «флаг не задан».
type Overrides struct {
	Host string
	Port int
}

// Resolve читает .env (обязателен, если envFileSet — то есть флаг --env-file задан вручную),
// затем переменные окружения и в конце применяет флаги. Все ошибки валидации собираются вместе.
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

// readDotEnv загружает .env, не перекрывая уже установленные переменные окружения.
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

// fromEnv читает переменные окружения поверх значений по умолчанию.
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

// applyTo перекрывает значения конфига флагами; некорректное значение флага не применяется.
func (o Overrides) applyTo(cfg *Config) []string {
	var problems []string

	if o.Host != "" {
		if err := validateHost(o.Host); err != nil {
			problems = append(problems, fmt.Sprintf("--host=%q: %v", o.Host, err))
		} else {
			cfg.Host = strings.TrimSpace(o.Host)
		}
	}

	// Порт 0 — «флаг не задан»: настоящий порт 0 всё равно невалиден.
	if o.Port != 0 {
		if err := validatePort(o.Port); err != nil {
			problems = append(problems, fmt.Sprintf("--port=%d: %v", o.Port, err))
		} else {
			cfg.Port = o.Port
		}
	}

	return problems
}

// validateHost проверяет IP-адрес или хостнейм. Порт здесь не разрешён: он задаётся отдельно.
// IPv6 с областью вида fe80::1%eth0 не поддерживается — обычно достаточно обычного адреса.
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
