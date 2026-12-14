// Package testdb создаёт для теста отдельную базу с применёнными миграциями.
// База разработки не затрагивается.
package testdb

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// DB - тестовая база, открытая под двумя ролями.
type DB struct {
	App   *pgxpool.Pool // market_app: так к базе обращается API
	Owner *pgxpool.Pool // market_migrator: подготовка данных теста
}

// New создаёт базу и удаляет её после теста. Без настроек окружения тест
// падает, а не пропускается: пропуск скрыл бы непроверенную изоляцию.
func New(t *testing.T) DB {
	t.Helper()
	ctx := context.Background()
	name := "test_" + strings.ToLower(rand.Text())

	admin, err := pgx.Connect(ctx, env(t, "TEST_ADMIN_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect to PostgreSQL (npm run db:up): %v", err)
	}
	t.Cleanup(func() { admin.Close(ctx) })
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name+" OWNER market_migrator"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop test database: %v", err)
		}
	})

	owner := open(t, env(t, "GOOSE_DBSTRING"), name)
	migrate(t, owner)
	return DB{App: open(t, env(t, "DATABASE_URL"), name), Owner: owner}
}

func env(t *testing.T, key string) string {
	t.Helper()
	value := os.Getenv(key)
	if value == "" {
		t.Fatalf("%s is not set: run tests with `npm test`, compare .env with .env.example", key)
	}
	return value
}

func open(t *testing.T, rawURL, database string) *pgxpool.Pool {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal("invalid database URL") // ошибка url.Parse содержит пароль
	}
	u.Path = "/" + database
	pool, err := pgxpool.New(context.Background(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func migrate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "../../../../db/migrations")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(context.Background()); err != nil {
		t.Fatal(err)
	}
}
