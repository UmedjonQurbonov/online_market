package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const maxTextValue = 200

var (
	// ErrInvalidValue - значение не подходит к типу или ограничениям атрибута.
	ErrInvalidValue = errors.New("catalog: invalid attribute value")
	// ErrValueRequired - обязательный атрибут не заполнен.
	ErrValueRequired = errors.New("catalog: attribute value is required")
	// ErrSchemaChanged - такого атрибута у товаров этой категории нет. Обычно его
	// удалили, пока сотрудник заполнял форму.
	ErrSchemaChanged = errors.New("catalog: category attributes have changed")
)

// ValueError указывает, в каком атрибуте ошибка.
type ValueError struct {
	AttributeID pgtype.UUID
	Err         error
}

func (e *ValueError) Error() string { return fmt.Sprintf("%v: %s", e.Err, e.AttributeID) }
func (e *ValueError) Unwrap() error { return e.Err }

// Value - значение атрибута у товара. Заполнено только то, что нужно его типу.
type Value struct {
	AttributeID pgtype.UUID      `json:"attribute_id"`
	OptionIDs   []pgtype.UUID    `json:"option_ids"` // у select один
	Number      *decimal.Decimal `json:"number"`
	Flag        *bool            `json:"flag"`
	TextRU      string           `json:"text_ru"`
	TextTG      string           `json:"text_tg"`
}

func (v Value) empty() bool {
	return len(v.OptionIDs) == 0 && v.Number == nil && v.Flag == nil && v.TextRU == "" && v.TextTG == ""
}

func compareIDs(a, b pgtype.UUID) int { return bytes.Compare(a.Bytes[:], b.Bytes[:]) }

// cleanValues проверяет значения по схеме категории с загруженными вариантами.
// Пустые убирает, остальные упорядочивает, чтобы их можно было сравнивать.
func cleanValues(schema []Attribute, values []Value) ([]Value, error) {
	given := map[pgtype.UUID]Value{}
	for _, v := range values {
		if _, repeated := given[v.AttributeID]; repeated {
			return nil, &ValueError{v.AttributeID, ErrInvalidValue}
		}
		given[v.AttributeID] = v
	}
	var cleaned []Value
	for _, attribute := range schema {
		value := given[attribute.ID]
		delete(given, attribute.ID)
		value.TextRU, value.TextTG = strings.TrimSpace(value.TextRU), strings.TrimSpace(value.TextTG)
		if attribute.DistinguishesVariants {
			// Значение отличия задаётся у каждого варианта, а не у товара.
			if !value.empty() {
				return nil, &ValueError{attribute.ID, ErrInvalidValue}
			}
			continue
		}
		if value.empty() {
			if attribute.Required {
				return nil, &ValueError{attribute.ID, ErrValueRequired}
			}
			continue
		}
		if !attribute.accepts(value) {
			return nil, &ValueError{attribute.ID, ErrInvalidValue}
		}
		value.OptionIDs = slices.SortedFunc(slices.Values(value.OptionIDs), compareIDs)
		cleaned = append(cleaned, value)
	}
	if len(given) > 0 {
		return nil, ErrSchemaChanged
	}
	slices.SortFunc(cleaned, func(a, b Value) int { return compareIDs(a.AttributeID, b.AttributeID) })
	return cleaned, nil
}

// accepts сообщает, что непустое значение подходит атрибуту.
func (a Attribute) accepts(v Value) bool {
	// Лишнее поле - ошибка: например, число у текстового атрибута.
	only := Value{AttributeID: v.AttributeID}
	switch a.Type {
	case Text:
		only.TextRU, only.TextTG = v.TextRU, v.TextTG
	case Number:
		only.Number = v.Number
	case Boolean:
		only.Flag = v.Flag
	case Select, Multiselect:
		only.OptionIDs = v.OptionIDs
	}
	if only.empty() || len(v.OptionIDs) != len(only.OptionIDs) || v.Number != only.Number || v.Flag != only.Flag ||
		v.TextRU != only.TextRU || v.TextTG != only.TextTG {
		return false
	}
	switch a.Type {
	case Text:
		_, errRU := store.CleanLine(v.TextRU, maxTextValue)
		_, errTG := store.CleanLine(v.TextTG, maxTextValue)
		return errRU == nil && (v.TextTG == "" || errTG == nil)
	case Number:
		return v.Number.Fits(a.Decimals) && (a.Min == nil || *v.Number >= *a.Min) && (a.Max == nil || *v.Number <= *a.Max)
	case Boolean:
		return true
	}
	if a.Type == Select && len(v.OptionIDs) != 1 {
		return false
	}
	return ownOptions(optionsWithIDs(v.OptionIDs), a.Options)
}

func optionsWithIDs(ids []pgtype.UUID) []Option {
	options := make([]Option, len(ids))
	for i, id := range ids {
		options[i].ID = id
	}
	return options
}

// loadValues возвращает все значения товара, в том числе тех атрибутов, которых
// больше нет в схеме его категории.
func loadValues(ctx context.Context, q *queries.Queries, productID pgtype.UUID) ([]Value, error) {
	rows, err := q.ListProductValues(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("list product values: %w", err)
	}
	var values []Value
	for _, row := range rows {
		if n := len(values); row.OptionID.Valid && n > 0 && values[n-1].AttributeID == row.AttributeID {
			values[n-1].OptionIDs = append(values[n-1].OptionIDs, row.OptionID)
			continue
		}
		value := Value{AttributeID: row.AttributeID, Number: decimal.FromNumeric(row.Number), TextRU: row.TextRu.String, TextTG: row.TextTg.String}
		if row.OptionID.Valid {
			value.OptionIDs = []pgtype.UUID{row.OptionID}
		}
		if row.Flag.Valid {
			value.Flag = &row.Flag.Bool
		}
		values = append(values, value)
	}
	return values, nil
}

// saveValues заменяет значения товара и его вариантов.
func saveValues(ctx context.Context, q *queries.Queries, productID pgtype.UUID, values []Value, variants []Variant) error {
	if err := q.DeleteProductValues(ctx, productID); err != nil {
		return fmt.Errorf("delete product values: %w", err)
	}
	var rows []queries.CreateProductValueParams
	for _, v := range values {
		row := queries.CreateProductValueParams{ProductID: productID, AttributeID: v.AttributeID, Number: decimal.ToNumeric(v.Number)}
		if v.Flag != nil {
			row.Flag = pgtype.Bool{Bool: *v.Flag, Valid: true}
		}
		if v.TextRU != "" {
			row.TextRu = pgtype.Text{String: v.TextRU, Valid: true}
			row.TextTg = pgtype.Text{String: v.TextTG, Valid: true}
		}
		if len(v.OptionIDs) == 0 {
			rows = append(rows, row)
		}
		for _, id := range v.OptionIDs {
			row.OptionID = id
			rows = append(rows, row)
		}
	}
	for _, variant := range variants {
		for _, v := range variant.Values {
			rows = append(rows, queries.CreateProductValueParams{
				ProductID: productID, VariantID: variant.ID, AttributeID: v.AttributeID, OptionID: v.OptionID,
			})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	var failed error
	q.CreateProductValue(ctx, rows).Exec(func(_ int, err error) {
		if err != nil && failed == nil {
			failed = fmt.Errorf("create product value: %w", err)
		}
	})
	return failed
}
