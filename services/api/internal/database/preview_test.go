package database_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Хеш токена открывает только свою строку и только для чтения, а магазин
// находится лишь по своему адресу.
func TestPreviewTokenContext(t *testing.T) {
	db, storeA, storeB := newTenants(t)
	hashA, hashB := sha256.Sum256([]byte("token-a")), sha256.Sum256([]byte("token-b"))
	if _, err := db.Owner.Exec(t.Context(),
		"INSERT INTO store_previews (token_hash, tenant_id) VALUES ($1, $2), ($3, $4)", hashA[:], storeA, hashB[:], storeB); err != nil {
		t.Fatal(err)
	}
	const visible = "SELECT tenant_id::text FROM store_previews"
	for range 10 { // больше, чем соединений в пуле
		found, err := db.App.FindPreviewStore(t.Context(), "store-b", hashB)
		if err != nil || found.ID != storeB {
			t.Fatalf("store = %+v, %v", found, err)
		}
		expectTexts(t, db.App.Pool(), visible) // контекст не остаётся в пуле
	}
	if _, err := db.App.FindPreviewStore(t.Context(), "store-a", hashB); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("foreign token: %v", err)
	}
	if _, err := db.App.FindPreviewStore(t.Context(), "store-a", sha256.Sum256([]byte("x"))); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unknown token: %v", err)
	}

	tx, err := db.App.Pool().Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), "SELECT set_config('app.preview_token_hash', $1, true)", hex.EncodeToString(hashA[:])); err != nil {
		t.Fatal(err)
	}
	expectTexts(t, tx, visible, storeA.String())
	if tag, err := tx.Exec(t.Context(), "DELETE FROM store_previews"); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("delete: %s, %v", tag, err)
	}
	if _, err := tx.Exec(t.Context(), "SELECT token_hash FROM store_previews"); pgError(err).Code != insufficientPrivilege {
		t.Errorf("token hash is readable: %v", err)
	}
}
