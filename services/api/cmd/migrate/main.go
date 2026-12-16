// Command migrate применяет миграции в production: migrate up или migrate status.
// В разработке используется npm run db:migrate. Отката нет намеренно (ADR-011):
// прежняя версия кода должна работать и с новой схемой.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || args[0] != "up" && args[0] != "status" {
		return errors.New("usage: migrate up|status")
	}
	db, err := sql.Open("pgx", os.Getenv("MIGRATIONS_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	ctx := context.Background()
	if args[0] == "status" {
		return goose.StatusContext(ctx, db, os.Getenv("MIGRATIONS_DIR"))
	}
	return goose.UpContext(ctx, db, os.Getenv("MIGRATIONS_DIR"))
}
