package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	// MaxVariantAttributes - сколько атрибутов-отличий может быть в схеме категории.
	MaxVariantAttributes = 2
	// MaxVariants - сколько вариантов может быть у товара.
	MaxVariants = 100
)

var (
	// ErrInvalidVariantAttribute - отличать варианты может только атрибут select.
	ErrInvalidVariantAttribute = errors.New("catalog: only select attribute can distinguish variants")
	// ErrVariantAttributeLimit - в схеме стало бы больше MaxVariantAttributes отличий.
	ErrVariantAttributeLimit = errors.New("catalog: variant attribute limit reached")
	// ErrAttributeInUse - признак отличия нельзя изменить, пока атрибут заполнен у товаров.
	ErrAttributeInUse = errors.New("catalog: attribute is in use")
	// ErrVariantsNotDistinct - у двух вариантов товара одинаковые значения отличий.
	ErrVariantsNotDistinct = errors.New("catalog: variants are not distinct")
	// ErrVariantsWouldMerge - после удаления атрибута или переноса категории
	// варианты какого-то товара перестанут отличаться.
	ErrVariantsWouldMerge = errors.New("catalog: variants would become identical")
)

// VariantValue - значение атрибута-отличия у варианта.
type VariantValue struct {
	AttributeID pgtype.UUID `json:"attribute_id"`
	OptionID    pgtype.UUID `json:"option_id"`
}

// variantAttributes - атрибуты-отличия из схемы.
func variantAttributes(schema []Attribute) []Attribute {
	return slices.DeleteFunc(slices.Clone(schema), func(a Attribute) bool { return !a.DistinguishesVariants })
}

// cleanVariantValues проверяет значения отличий у вариантов по схеме с
// загруженными вариантами выбора и упорядочивает их. Пустое значение тоже
// считается значением, но сочетания у вариантов не должны повторяться.
func cleanVariantValues(schema []Attribute, variants []Variant) error {
	attributes := variantAttributes(schema)
	seen := map[string]bool{}
	for i := range variants {
		given := map[pgtype.UUID]pgtype.UUID{}
		for _, v := range variants[i].Values {
			if _, repeated := given[v.AttributeID]; repeated {
				return &ValueError{v.AttributeID, ErrInvalidValue}
			}
			given[v.AttributeID] = v.OptionID
		}
		var cleaned []VariantValue
		for _, a := range attributes {
			option, ok := given[a.ID]
			delete(given, a.ID)
			if !ok || !option.Valid {
				if a.Required {
					return &ValueError{a.ID, ErrValueRequired}
				}
				continue
			}
			if !slices.ContainsFunc(a.Options, func(o Option) bool { return o.ID == option }) {
				return &ValueError{a.ID, ErrInvalidValue}
			}
			cleaned = append(cleaned, VariantValue{AttributeID: a.ID, OptionID: option})
		}
		for id := range given {
			if slices.ContainsFunc(schema, func(a Attribute) bool { return a.ID == id }) {
				return &ValueError{id, ErrInvalidValue} // атрибут не различает варианты
			}
			return ErrSchemaChanged
		}
		slices.SortFunc(cleaned, func(a, b VariantValue) int { return compareIDs(a.AttributeID, b.AttributeID) })
		variants[i].Values = cleaned
		key := variantKey(attributes, cleaned)
		if seen[key] {
			return ErrVariantsNotDistinct
		}
		seen[key] = true
	}
	return nil
}

// variantKey - сочетание значений отличий из attributes. Значения других
// атрибутов не учитываются.
func variantKey(attributes []Attribute, values []VariantValue) string {
	var key strings.Builder
	for _, a := range attributes {
		key.WriteString("|")
		for _, v := range values {
			if v.AttributeID == a.ID {
				key.WriteString(v.OptionID.String())
			}
		}
	}
	return key.String()
}

// checkDistinct проверяет, что у товаров из categoryIDs с несколькими вариантами
// сочетания отличий не повторяются, если категории и атрибуты станут такими.
func checkDistinct(ctx context.Context, q *queries.Queries, categories tree, attributes []Attribute, categoryIDs []pgtype.UUID) error {
	rows, err := q.ListMultiVariantProducts(ctx, categoryIDs)
	if err != nil {
		return fmt.Errorf("list multi-variant products: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	products := make([]Product, len(rows))
	for i, row := range rows {
		products[i] = Product{ID: row.ID, ProductInput: ProductInput{CategoryID: row.CategoryID}}
	}
	if err := loadVariants(ctx, q, products); err != nil {
		return err
	}
	for _, p := range products {
		schema := variantAttributes(schemaOf(categories, attributes, p.CategoryID))
		seen := map[string]bool{}
		for _, v := range p.Variants {
			key := variantKey(schema, v.Values)
			if seen[key] {
				return ErrVariantsWouldMerge
			}
			seen[key] = true
		}
	}
	return nil
}

// loadVariantValues заполняет значения отличий у вариантов товаров.
func loadVariantValues(ctx context.Context, q *queries.Queries, products []Product) error {
	variants := map[pgtype.UUID]*Variant{}
	ids := make([]pgtype.UUID, len(products))
	for i := range products {
		ids[i] = products[i].ID
		for j := range products[i].Variants {
			variants[products[i].Variants[j].ID] = &products[i].Variants[j]
		}
	}
	rows, err := q.ListVariantValues(ctx, ids)
	if err != nil {
		return fmt.Errorf("list variant values: %w", err)
	}
	for _, row := range rows {
		// В корзине бывают не все варианты товара.
		if v, ok := variants[row.VariantID]; ok {
			v.Values = append(v.Values, VariantValue{AttributeID: row.AttributeID, OptionID: row.OptionID})
		}
	}
	return nil
}
