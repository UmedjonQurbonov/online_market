// Package config читает настройки API из переменных окружения.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	defaultAddr     = "127.0.0.1:8090"
	minSecretLength = 32
	// devPrefix отмечает секреты из .env.example. Они лежат в публичном
	// репозитории, поэтому в production не принимаются.
	devPrefix = "dev-"
)

// Config - проверенные настройки API.
type Config struct {
	Addr        string
	DatabaseURL string
	InternalKey string
	OTPSecret   string
	// Лимиты отправки SMS с кодами.
	OTPMaxPerIPHour int32
	OTPMaxPerDay    int32
}

// Load читает и проверяет настройки. Без APP_ENV действуют правила production:
// забытая переменная не должна ослаблять защиту. Ошибки не содержат секретов.
func Load(getenv func(string) string) (Config, error) {
	production := true
	switch env := getenv("APP_ENV"); env {
	case "", "production":
	case "development":
		production = false
	default:
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", env)
	}

	cfg := Config{Addr: getenv("API_ADDR"), DatabaseURL: getenv("DATABASE_URL")}
	if cfg.Addr == "" {
		cfg.Addr = defaultAddr
	}

	var err error
	if cfg.InternalKey, err = secret(getenv, "API_INTERNAL_KEY", production); err != nil {
		return Config{}, err
	}
	if cfg.OTPSecret, err = secret(getenv, "OTP_SECRET", production); err != nil {
		return Config{}, err
	}
	if cfg.InternalKey == cfg.OTPSecret {
		return Config{}, errors.New("API_INTERNAL_KEY and OTP_SECRET must differ")
	}

	if cfg.OTPMaxPerIPHour, err = limit(getenv, "OTP_MAX_PER_IP_HOUR", 20); err != nil {
		return Config{}, err
	}
	if cfg.OTPMaxPerDay, err = limit(getenv, "OTP_MAX_PER_DAY", 500); err != nil {
		return Config{}, err
	}

	// TODO(stage-8): настоящий провайдер. До него API в production не запускается.
	if provider := getenv("SMS_PROVIDER"); provider != "fake" {
		return Config{}, fmt.Errorf("SMS_PROVIDER must be fake (other providers are not implemented yet), got %q", provider)
	}
	if production {
		return Config{}, errors.New("SMS_PROVIDER=fake is not allowed in production: it prints login codes")
	}
	return cfg, nil
}

// limit читает положительное число. Ноль не означает «без лимита»: отключить
// защиту настройкой нельзя.
func limit(getenv func(string) string, name string, fallback int32) (int32, error) {
	value := getenv(name)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(value, 10, 32)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive number, got %q", name, value)
	}
	return int32(n), nil
}

func secret(getenv func(string) string, name string, production bool) (string, error) {
	value := getenv(name)
	if len(value) < minSecretLength {
		return "", fmt.Errorf("%s must be at least %d bytes (see .env.example)", name, minSecretLength)
	}
	if production && strings.HasPrefix(value, devPrefix) {
		return "", fmt.Errorf("%s from .env.example is not allowed in production (set APP_ENV=development for local work)", name)
	}
	return value, nil
}
