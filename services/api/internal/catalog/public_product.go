package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
)

// PublicProduct - страница товара на витрине.
type PublicProduct struct {
	Product
	CategoryNumber int
	// Attributes - заполненные характеристики с признаком OnCard.
	Attributes []PublicAttribute
	// Choices - чем отличаются варианты. Options - только те, что есть у вариантов.
	Choices []Attribute
	// InStock - можно ли купить вариант с тем же номером в Variants.
	InStock []bool
}

// PublicAttribute - характеристика товара. Options - только выбранные у товара.
type PublicAttribute struct {
	Attribute
	Value Value
}

// PublicProduct возвращает товар в продаже по номеру из адреса. Черновик, архив
// и неизвестный номер - ErrNotFound.
func (s *Service) PublicProduct(ctx context.Context, storeID pgtype.UUID, number int32) (PublicProduct, error) {
	var found PublicProduct
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		id, err := q.SaleProductID(ctx, number)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("sale product: %w", err)
		}
		if found.Product, err = loadProduct(ctx, q, id); err != nil {
			return err
		}
		categories, err := load(ctx, q)
		if err != nil {
			return err
		}
		category, _ := categories.find(found.CategoryID)
		found.CategoryNumber = category.Number
		attributes, err := loadAttributes(ctx, q)
		if err != nil {
			return err
		}
		schema := schemaOf(categories, attributes, found.CategoryID)
		if err := loadOptions(ctx, q, schema); err != nil {
			return err
		}
		found.describe(schema)
		return found.loadStock(ctx, q)
	})
	if err != nil {
		return PublicProduct{}, err
	}
	return found, nil
}

// describe раскладывает значения товара по атрибутам в порядке схемы. Значения
// атрибутов не из схемы остались после переноса категории и не показываются.
func (p *PublicProduct) describe(schema []Attribute) {
	for _, a := range schema {
		used := map[pgtype.UUID]bool{}
		if a.DistinguishesVariants {
			for _, v := range p.Variants {
				used[v.Option(a.ID)] = true
			}
		}
		i := slices.IndexFunc(p.Values, func(v Value) bool { return v.AttributeID == a.ID })
		if i >= 0 {
			for _, id := range p.Values[i].OptionIDs {
				used[id] = true
			}
		}
		a.Options = slices.DeleteFunc(slices.Clone(a.Options), func(o Option) bool { return !used[o.ID] })
		switch {
		case a.DistinguishesVariants && len(a.Options) > 0:
			p.Choices = append(p.Choices, a)
		case a.OnCard && i >= 0:
			p.Attributes = append(p.Attributes, PublicAttribute{Attribute: a, Value: p.Values[i]})
		}
	}
}

// loadStock считает наличие так же, как корзина: просроченный резерв товар уже
// не занимает.
func (p *PublicProduct) loadStock(ctx context.Context, q *queries.Queries) error {
	ids := make([]pgtype.UUID, len(p.Variants))
	for i, v := range p.Variants {
		ids[i] = v.ID
	}
	rows, err := q.ListSaleVariants(ctx, ids)
	if err != nil {
		return fmt.Errorf("list sale variants: %w", err)
	}
	p.InStock = make([]bool, len(ids))
	for _, row := range rows {
		p.InStock[slices.Index(ids, row.ID)] = *decimal.FromNumeric(row.Available) >= p.Quantity.Min
	}
	return nil
}

// Option - значение отличия у варианта, пустой ID - не указано.
func (v Variant) Option(attributeID pgtype.UUID) pgtype.UUID {
	for _, value := range v.Values {
		if value.AttributeID == attributeID {
			return value.OptionID
		}
	}
	return pgtype.UUID{}
}
