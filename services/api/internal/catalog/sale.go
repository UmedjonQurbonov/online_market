package catalog

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

// Choice - отличие варианта словами: «Размер: M».
type Choice struct {
	NameRU, NameTG   string
	ValueRU, ValueTG string
}

// SaleVariant - вариант активного товара глазами покупателя.
type SaleVariant struct {
	ID, ProductID  pgtype.UUID
	ProductNumber  int
	NameRU, NameTG string
	SKU            string
	Choices        []Choice // по порядку атрибутов
	ImageID        pgtype.UUID
	Quantity       quantity.Rule
	Price          money.Amount
	OldPrice       *money.Amount
	Available      decimal.Decimal // сколько можно купить сейчас
}

// SaleVariants возвращает варианты ids, которые сейчас продаются. Черновиков,
// архива и чужих товаров в ответе нет. Вызывается в транзакции магазина.
func SaleVariants(ctx context.Context, q *queries.Queries, ids []pgtype.UUID) (map[pgtype.UUID]SaleVariant, error) {
	found := map[pgtype.UUID]SaleVariant{}
	rows, err := q.ListSaleVariants(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list sale variants: %w", err)
	}
	if len(rows) == 0 {
		return found, nil
	}
	// Отличия и фотографии загружаются так же, как для списка товаров.
	var products []Product
	for _, row := range rows {
		i := slices.IndexFunc(products, func(p Product) bool { return p.ID == row.ProductID })
		if i < 0 {
			i = len(products)
			products = append(products, Product{ID: row.ProductID, ProductInput: ProductInput{CategoryID: row.CategoryID}})
		}
		products[i].Variants = append(products[i].Variants, Variant{ID: row.ID})
	}
	if err := loadVariantValues(ctx, q, products); err != nil {
		return nil, err
	}
	if err := loadMainImages(ctx, q, products); err != nil {
		return nil, err
	}
	categories, err := load(ctx, q)
	if err != nil {
		return nil, err
	}
	attributes, err := loadAttributes(ctx, q)
	if err != nil {
		return nil, err
	}
	attributes = variantAttributes(attributes)
	if err := loadOptions(ctx, q, attributes); err != nil {
		return nil, err
	}
	for _, row := range rows {
		v := SaleVariant{
			ID: row.ID, ProductID: row.ProductID, ProductNumber: int(row.Number), NameRU: row.NameRu, NameTG: row.NameTg, SKU: row.Sku,
			Quantity: quantity.Rule{
				Unit: quantity.Unit(row.Unit), Min: *decimal.FromNumeric(row.MinQuantity), Step: *decimal.FromNumeric(row.QuantityStep),
			},
			Price:     money.Amount{Minor: row.PriceMinor, Currency: money.Currency(row.CurrencyCode)},
			Available: *decimal.FromNumeric(row.Available),
		}
		if row.OldPriceMinor.Valid {
			v.OldPrice = &money.Amount{Minor: row.OldPriceMinor.Int64, Currency: v.Price.Currency}
		}
		product := products[slices.IndexFunc(products, func(p Product) bool { return p.ID == row.ProductID })]
		if len(product.Images) > 0 {
			v.ImageID = product.Images[0].ID
		}
		values := product.Variants[slices.IndexFunc(product.Variants, func(other Variant) bool { return other.ID == row.ID })].Values
		v.Choices = choices(schemaOf(categories, attributes, row.CategoryID), values)
		found[v.ID] = v
	}
	return found, nil
}

// choices называет отличия варианта. Значения атрибутов не из schema остались
// после переноса категории и покупателю не показываются.
func choices(schema []Attribute, values []VariantValue) []Choice {
	var named []Choice
	for _, a := range schema {
		for _, value := range values {
			i := slices.IndexFunc(a.Options, func(o Option) bool { return o.ID == value.OptionID })
			if value.AttributeID == a.ID && i >= 0 {
				named = append(named, Choice{NameRU: a.NameRU, NameTG: a.NameTG, ValueRU: a.Options[i].NameRU, ValueTG: a.Options[i].NameTG})
			}
		}
	}
	return named
}
