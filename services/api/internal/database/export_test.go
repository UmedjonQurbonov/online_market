package database

import "github.com/jackc/pgx/v5/pgxpool"

// Pool доступен только тестам этого пакета: они проверяют запросы без контекста.
func (db *DB) Pool() *pgxpool.Pool { return db.pool }
