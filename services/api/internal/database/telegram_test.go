package database_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Хеш токена показывает только свою строку и только для чтения, подключения в
// этом контексте не видны.
func TestTelegramTokenContext(t *testing.T) {
	db, storeA, storeB, _ := newMembers(t)
	hashA, hashB := sha256.Sum256([]byte("token-a")), sha256.Sum256([]byte("token-b"))
	for hash, store := range map[[32]byte]any{hashA: storeA, hashB: storeB} {
		if _, err := db.Owner.Exec(t.Context(), `INSERT INTO telegram_tokens (token_hash, tenant_id, user_id, lang)
			SELECT $1, tenant_id, user_id, 'ru' FROM store_members WHERE tenant_id = $2 LIMIT 1`, hash[:], store); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Owner.Exec(t.Context(), "INSERT INTO telegram_links (tenant_id, user_id, chat_id, name, lang) SELECT tenant_id, user_id, 1, '', 'ru' FROM store_members"); err != nil {
		t.Fatal(err)
	}
	const visible = "SELECT tenant_id::text FROM telegram_tokens"
	for range 10 { // больше, чем соединений в пуле
		if found, err := db.App.FindTelegramToken(t.Context(), hashB); err != nil || found != storeB {
			t.Fatalf("store = %v, %v", found, err)
		}
		expectTexts(t, db.App.Pool(), visible)
	}
	if _, err := db.App.FindTelegramToken(t.Context(), sha256.Sum256([]byte("x"))); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unknown token: %v", err)
	}
	tx, err := db.App.Pool().Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), "SELECT set_config('app.telegram_token_hash', $1, true)", hex.EncodeToString(hashA[:])); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, tx, visible, storeA.String())
	expectTexts(t, tx, "SELECT name FROM telegram_links")
	if tag, err := tx.Exec(t.Context(), "DELETE FROM telegram_tokens"); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("delete: %s, %v", tag, err)
	}
}
