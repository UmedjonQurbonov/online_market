package database_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

func addOrder(t *testing.T, db testdb.DB, storeID pgtype.UUID, token string) (orderID pgtype.UUID) {
	t.Helper()
	hash := sha256.Sum256([]byte(token))
	err := db.Owner.QueryRow(t.Context(), `
		WITH o AS (
			INSERT INTO orders (tenant_id, number, guest_hash, idempotency_key, request_hash, customer_name, customer_phone, comment, lang,
				consent_version, method, address, landmark, subtotal_minor, discount_minor, total_minor, currency_code)
			VALUES ($1, 1001, $2, uuidv7(), $2, 'x', '+992900000001', '', 'ru', '1', 'pickup', '', '', 100, 0, 100, 'TJS')
			RETURNING id
		)
		INSERT INTO order_links (token_hash, tenant_id, order_id) SELECT $2, $1, id FROM o
		RETURNING order_id`, storeID, hash[:]).Scan(&orderID)
	if err != nil {
		t.Fatal(err)
	}
	return orderID
}

const visibleLinks = "SELECT order_id::text FROM order_links ORDER BY 1"

// Хеш токена открывает только свою ссылку и только для чтения. Заказ в этом
// контексте не виден.
func TestOrderTokenContext(t *testing.T) {
	db, storeA, storeB := newTenants(t)
	orderA, orderB := addOrder(t, db, storeA, "token-a"), addOrder(t, db, storeB, "token-b")

	for range 10 { // больше, чем соединений в пуле
		link, err := db.App.FindOrderLink(t.Context(), sha256.Sum256([]byte("token-b")))
		if err != nil || link.TenantID != storeB || link.OrderID != orderB || link.Expired {
			t.Fatalf("link = %+v, %v", link, err)
		}
		expectTexts(t, db.App.Pool(), visibleLinks) // контекст не остаётся в пуле
	}
	if _, err := db.App.FindOrderLink(t.Context(), sha256.Sum256([]byte("token-c"))); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unknown token: %v", err)
	}

	// Магазин видит только свои ссылки.
	err := db.App.WithTenantTx(t.Context(), storeA, func(tx pgx.Tx) error {
		expectTexts(t, tx, visibleLinks, orderA.String())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	inTokenTx := func(fn func(tx pgx.Tx)) {
		t.Helper()
		tx, err := db.App.Pool().Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(t.Context())
		hash := sha256.Sum256([]byte("token-a"))
		if _, err := tx.Exec(t.Context(), "SELECT set_config('app.order_token_hash', $1, true)", hex.EncodeToString(hash[:])); err != nil {
			t.Fatal(err)
		}
		fn(tx)
	}
	inTokenTx(func(tx pgx.Tx) {
		expectTexts(t, tx, visibleLinks, orderA.String())
		expectTexts(t, tx, "SELECT customer_phone FROM orders")
		expectTexts(t, tx, "SELECT slug FROM stores WHERE id = (SELECT tenant_id FROM order_links)")
		if tag, err := tx.Exec(t.Context(), "UPDATE order_links SET expires_at = NULL"); err != nil || tag.RowsAffected() != 0 {
			t.Errorf("update: %s, %v", tag, err)
		}
	})
	inTokenTx(func(tx pgx.Tx) {
		if _, err := tx.Exec(t.Context(), "SELECT token_hash FROM order_links"); pgError(err).Code != insufficientPrivilege {
			t.Errorf("token hash is readable: %v", err)
		}
	})
}
