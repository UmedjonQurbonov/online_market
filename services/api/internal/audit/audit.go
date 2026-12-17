// Package audit добавляет записи в аудит-лог (ADR-005).
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// Action - что сделал пользователь. Значения хранятся в базе, переименовывать
// их нельзя.
type Action string

const (
	UserLogin      Action = "user.login"
	UserLogout     Action = "user.logout"
	PasswordSet    Action = "user.password_set"
	PlatformLogin  Action = "platform.login"
	PlatformLogout Action = "platform.logout"
	StoreCreate    Action = "store.create"
	StoreUpdate    Action = "store.update"
	StorePublish   Action = "store.publish"
	StoreUnpublish Action = "store.unpublish"
	CategoryCreate Action = "category.create"
	CategoryUpdate Action = "category.update"
	CategoryDelete Action = "category.delete"

	AttributeCreate Action = "attribute.create"
	AttributeUpdate Action = "attribute.update"
	AttributeDelete Action = "attribute.delete"
	TemplateApply   Action = "template.apply"
	ProductCreate   Action = "product.create"
	ProductUpdate   Action = "product.update"
	ProductDelete   Action = "product.delete"
	StockUpdate     Action = "stock.update"
	ImageAdd        Action = "image.add"
	ImageDelete     Action = "image.delete"
	CheckoutUpdate  Action = "checkout.update"
	BrandingUpdate  Action = "branding.update"
	OrderStatus     Action = "order.status"

	TelegramConnect    Action = "telegram.connect"
	TelegramDisconnect Action = "telegram.disconnect"
)

// Change - прежнее и новое значение поля. У созданного
// объекта прежнего нет, у удалённого новое - null.
type Change struct {
	Old any `json:"old,omitempty"`
	New any `json:"new"`
}

// Entry - одна запись. Магазин в ней не указывается: его берёт из контекста
// транзакции база. Коды входа, токены и ключи записывать нельзя.
type Entry struct {
	UserID   pgtype.UUID
	Action   Action
	ObjectID pgtype.UUID // пусто, если действие не относится к объекту
	Changes  map[string]Change
}

// Record добавляет запись. Вызывается в транзакции самого действия: если
// записать не удалось, действие тоже отменяется.
func Record(ctx context.Context, q *queries.Queries, e Entry) error {
	changes := []byte("{}")
	if len(e.Changes) > 0 {
		var err error
		if changes, err = json.Marshal(e.Changes); err != nil {
			return fmt.Errorf("encode audit changes: %w", err)
		}
	}
	err := q.AppendAudit(ctx, queries.AppendAuditParams{
		UserID: e.UserID, Action: string(e.Action), ObjectID: e.ObjectID, Changes: changes,
	})
	if err != nil {
		return fmt.Errorf("append audit: %w", err)
	}
	return nil
}
