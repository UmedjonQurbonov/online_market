package config

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

const strongKey = "0123456789abcdef0123456789abcdef"

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoad(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://db", "API_INTERNAL_KEY": strongKey}))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Addr: defaultAddr, DatabaseURL: "postgres://db", InternalKey: strongKey}
	if cfg != want {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}
}

// Ключ из .env.example работает в разработке и не работает в production.
func TestExampleKeyIsDevelopmentOnly(t *testing.T) {
	example, err := os.ReadFile("../../../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^API_INTERNAL_KEY=(\S+)`).FindSubmatch(example)
	if match == nil {
		t.Fatal("API_INTERNAL_KEY is missing in .env.example")
	}
	key := string(match[1])

	if _, err := Load(env(map[string]string{"APP_ENV": "development", "API_INTERNAL_KEY": key})); err != nil {
		t.Errorf("development: %v", err)
	}
	for _, appEnv := range []string{"", "production"} {
		_, err := Load(env(map[string]string{"APP_ENV": appEnv, "API_INTERNAL_KEY": key}))
		if err == nil {
			t.Errorf("APP_ENV=%q accepts the key from .env.example", appEnv)
		} else if strings.Contains(err.Error(), key) {
			t.Errorf("error contains the key: %v", err)
		}
	}
}

func TestLoadRejects(t *testing.T) {
	for name, values := range map[string]map[string]string{
		"no key":      {"APP_ENV": "development"},
		"short key":   {"APP_ENV": "development", "API_INTERNAL_KEY": strongKey[1:]},
		"unknown env": {"APP_ENV": "prod", "API_INTERNAL_KEY": strongKey},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(env(values)); err == nil {
				t.Error("want an error")
			}
		})
	}
}
