// Package config читает настройки API из переменных окружения.
package config

import (
	"errors"
	"fmt"
	"strings"
)

const (
	defaultAddr          = "127.0.0.1:8090"
	minInternalKeyLength = 32
	// devPrefix отмечает секреты из .env.example. Они лежат в публичном
	// репозитории, поэтому в production не принимаются.
	devPrefix = "dev-"
)

// Config - проверенные настройки API.
type Config struct {
	Addr        string
	DatabaseURL string
	InternalKey string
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

	cfg := Config{
		Addr:        getenv("API_ADDR"),
		DatabaseURL: getenv("DATABASE_URL"),
		InternalKey: getenv("API_INTERNAL_KEY"),
	}
	if cfg.Addr == "" {
		cfg.Addr = defaultAddr
	}
	if len(cfg.InternalKey) < minInternalKeyLength {
		return Config{}, fmt.Errorf("API_INTERNAL_KEY must be at least %d bytes (see .env.example)", minInternalKeyLength)
	}
	if production && strings.HasPrefix(cfg.InternalKey, devPrefix) {
		return Config{}, errors.New("API_INTERNAL_KEY from .env.example is not allowed in production (set APP_ENV=development for local work)")
	}
	return cfg, nil
}
