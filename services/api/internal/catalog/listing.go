package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

const (
	// ListingPage - сколько товаров на странице витрины.
	ListingPage = 24
	// MaxListingPages - последняя страница, которую можно открыть.
	MaxListingPages = 100

	maxFilters      = 10
	maxFilterValues = 50
)

// ErrInvalidListing - нет такой страницы, сортировки, фильтра или значения.
var ErrInvalidListing = errors.New("catalog: invalid listing query")

// Sort - порядок товаров на витрине.
type Sort string

// relevance - сначала самые подходящие, только вместе с поиском.
const relevance Sort = "relevance"

// listingOrder - ORDER BY каждой сортировки. При равной цене сначала новые.
var listingOrder = map[Sort]string{
	"new":        "id DESC",
	"price_asc":  "price, id DESC",
	"price_desc": "price DESC, id DESC",
	relevance:    "place",
}

// PublicCategory - категория на витрине.
type PublicCategory struct {
	Category
	ParentNumber int  // 0 у категории верхнего уровня
	HasProducts  bool // есть товары в продаже, в том числе в подкатегориях
}

// PublicCategories возвращает все категории магазина по алфавиту русских названий.
func (s *Service) PublicCategories(ctx context.Context, storeID pgtype.UUID) ([]PublicCategory, error) {
	var found []PublicCategory
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		categories, err := load(ctx, q)
		if err != nil {
			return err
		}
		withProducts, err := q.ListSaleCategories(ctx)
		if err != nil {
			return fmt.Errorf("list sale categories: %w", err)
		}
		found = make([]PublicCategory, len(categories))
		for i, c := range categories {
			parent, _ := categories.find(c.ParentID)
			found[i] = PublicCategory{Category: c, ParentNumber: parent.Number}
			found[i].HasProducts = slices.ContainsFunc(categories.branch(c.ID), func(id pgtype.UUID) bool {
				return slices.Contains(withProducts, id)
			})
		}
		return nil
	})
	return found, err
}

// ProductName - то, из чего состоит адрес товара.
type ProductName struct {
	Number         int
	NameRU, NameTG string
}

// SaleProducts возвращает все товары в продаже. Их не больше MaxProducts.
func (s *Service) SaleProducts(ctx context.Context, storeID pgtype.UUID) ([]ProductName, error) {
	var found []ProductName
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		rows, err := queries.New(tx).ListSaleProductNames(ctx)
		if err != nil {
			return fmt.Errorf("list sale products: %w", err)
		}
		found = make([]ProductName, len(rows))
		for i, row := range rows {
			found[i] = ProductName{Number: int(row.Number), NameRU: row.NameRu, NameTG: row.NameTg}
		}
		return nil
	})
	return found, err
}

// AttributeFilter - условие на один атрибут. Заполнено то, что подходит его типу.
type AttributeFilter struct {
	AttributeID pgtype.UUID
	OptionIDs   []pgtype.UUID // Select и Multiselect: любое из значений
	Flag        *bool         // Boolean
	From, To    *decimal.Decimal
}

func (f AttributeFilter) fits(a Attribute) bool {
	hasRange := f.From != nil || f.To != nil
	switch a.Type {
	case Select, Multiselect:
		known := func(id pgtype.UUID) bool {
			return slices.ContainsFunc(a.Options, func(o Option) bool { return o.ID == id })
		}
		return len(f.OptionIDs) > 0 && f.Flag == nil && !hasRange &&
			!slices.ContainsFunc(f.OptionIDs, func(id pgtype.UUID) bool { return !known(id) })
	case Boolean:
		return f.Flag != nil && len(f.OptionIDs) == 0 && !hasRange
	case Number:
		return hasRange && f.Flag == nil && len(f.OptionIDs) == 0
	}
	return false
}

// ListingQuery - что покупатель выбрал на витрине.
type ListingQuery struct {
	Search             *string // nil - без поиска
	Category           int     // номер, 0 - весь каталог
	Sort               Sort
	Page               int // с единицы
	PriceFrom, PriceTo *money.Amount
	InStock            bool
	OnSale             bool              // только варианты со старой ценой
	Attributes         []AttributeFilter // только вместе с категорией
}

// ListingProduct - товар в списке. Цена и наличие - только по вариантам, которые
// подошли под фильтры.
type ListingProduct struct {
	ID             pgtype.UUID
	Number         int
	NameRU, NameTG string
	Unit           quantity.Unit
	ImageID        pgtype.UUID
	Price          money.Amount // наименьшая
	OldPrice       *money.Amount
	SeveralPrices  bool
	InStock        bool
	// VariantID - единственный вариант товара: его можно положить в корзину прямо
	// из списка. Пусто, если вариантов несколько и покупатель должен выбрать.
	VariantID   pgtype.UUID
	MinQuantity decimal.Decimal
}

// Filter - фильтр категории со значениями, которые есть у её товаров.
type Filter struct {
	Attribute                  // Options - только встречающиеся
	Flags     []bool           // у Boolean
	From, To  *decimal.Decimal // наименьшее и наибольшее у Number
}

// Listing - страница каталога витрины.
type Listing struct {
	Products []ListingProduct
	Total    int
	Pages    int
	Similar  bool // поиск не нашёл точных совпадений, это похожие товары
	// PriceMin и PriceMax - цены всей категории или всего найденного без учёта
	// фильтров, nil - товаров нет.
	PriceMin, PriceMax *money.Amount
	Filters            []Filter
}

// Listing возвращает товары, которые продаются. ErrNotFound - такой категории нет.
func (s *Service) Listing(ctx context.Context, storeID pgtype.UUID, query ListingQuery) (Listing, error) {
	if listingOrder[query.Sort] == "" || query.Page < 1 || query.Page > MaxListingPages ||
		(query.Sort == relevance && query.Search == nil) {
		return Listing{}, ErrInvalidListing
	}
	var found Listing
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		var branch []pgtype.UUID // nil - весь каталог
		var schema []Attribute
		if query.Category != 0 {
			categories, err := load(ctx, q)
			if err != nil {
				return err
			}
			i := slices.IndexFunc(categories, func(c Category) bool { return c.Number == query.Category })
			if i < 0 {
				return ErrNotFound
			}
			branch = categories.branch(categories[i].ID)
			attributes, err := loadAttributes(ctx, q)
			if err != nil {
				return err
			}
			// Атрибуты самих подкатегорий в фильтры не входят: у остальных
			// товаров категории их нет.
			schema = slices.DeleteFunc(schemaOf(categories, attributes, categories[i].ID), func(a Attribute) bool { return !a.Filterable })
			if err := loadOptions(ctx, q, schema); err != nil {
				return err
			}
		}
		var matches []pgtype.UUID // найденное поиском
		if query.Search != nil {
			var err error
			if matches, found.Similar, err = search(ctx, tx, *query.Search); err != nil {
				return err
			}
			if matches == nil {
				matches = []pgtype.UUID{}
			}
		}
		sql, args, err := listingSQL(query, matches, branch, schema)
		if err != nil {
			return err
		}
		if err := found.loadProducts(ctx, tx, sql, args); err != nil {
			return err
		}
		if err := found.loadImages(ctx, q); err != nil {
			return err
		}
		prices, err := q.PriceRange(ctx, queries.PriceRangeParams{
			AllCategories: branch == nil, CategoryIds: branch, AllProducts: matches == nil, ProductIds: matches,
		})
		if err != nil {
			return fmt.Errorf("price range: %w", err)
		}
		if prices.MaxMinor > 0 {
			found.PriceMin = &money.Amount{Minor: prices.MinMinor, Currency: money.TJS}
			found.PriceMax = &money.Amount{Minor: prices.MaxMinor, Currency: money.TJS}
		}
		found.Filters, err = loadFilters(ctx, q, schema, branch)
		return err
	})
	return found, err
}

// listingSQL собирает запрос страницы. Текст условий постоянный, значения
// покупателя передаются только параметрами.
//
// Цена, наличие и атрибуты-отличия проверяются у одного варианта: «размер M,
// белый, в наличии» не находит товар, у которого белый только L.
func listingSQL(query ListingQuery, matches, branch []pgtype.UUID, schema []Attribute) (string, []any, error) {
	var args []any
	arg := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	from, place := "products p", "0"
	if matches != nil {
		from = "unnest(" + arg(matches) + "::uuid[]) WITH ORDINALITY AS f (id, place) JOIN products p ON p.id = f.id"
		place = "min(f.place)"
	}
	product, variant := "", "" // условия на p и на v с остатком s
	if branch != nil {
		product += " AND p.category_id = ANY(" + arg(branch) + "::uuid[])"
	}
	if query.PriceFrom != nil {
		variant += " AND v.price_minor >= " + arg(query.PriceFrom.Minor)
	}
	if query.PriceTo != nil {
		variant += " AND v.price_minor <= " + arg(query.PriceTo.Minor)
	}
	if query.InStock {
		variant += " AND " + variantInStock
	}
	if query.OnSale {
		variant += " AND v.old_price_minor IS NOT NULL"
	}
	if len(query.Attributes) > maxFilters {
		return "", nil, ErrInvalidListing
	}
	used, values := map[pgtype.UUID]bool{}, 0
	for _, f := range query.Attributes {
		i := slices.IndexFunc(schema, func(a Attribute) bool { return a.ID == f.AttributeID })
		values += max(len(f.OptionIDs), 1)
		if i < 0 || used[f.AttributeID] || !f.fits(schema[i]) || values > maxFilterValues {
			return "", nil, ErrInvalidListing
		}
		used[f.AttributeID] = true
		condition := "a.attribute_id = " + arg(f.AttributeID)
		if len(f.OptionIDs) > 0 {
			condition += " AND a.option_id = ANY(" + arg(f.OptionIDs) + "::uuid[])"
		}
		if f.Flag != nil {
			condition += " AND a.flag = " + arg(*f.Flag)
		}
		if f.From != nil {
			condition += " AND a.number >= " + arg(decimal.ToNumeric(f.From))
		}
		if f.To != nil {
			condition += " AND a.number <= " + arg(decimal.ToNumeric(f.To))
		}
		exists := " AND EXISTS (SELECT FROM product_attribute_values a WHERE a.tenant_id = p.tenant_id AND a.product_id = p.id AND "
		if schema[i].DistinguishesVariants {
			variant += exists + "a.variant_id = v.id AND " + condition + ")"
		} else {
			product += exists + "a.variant_id IS NULL AND " + condition + ")"
		}
	}
	return strings.NewReplacer(
		"/*from*/", from, "/*place*/", place, "/*product*/", product, "/*variant*/", variant, "/*stock*/", variantInStock, "/*order*/", listingOrder[query.Sort],
		"/*limit*/", arg(ListingPage), "/*offset*/", arg((query.Page-1)*ListingPage),
	).Replace(listingTemplate), args, nil
}

// variantInStock - можно ли купить хотя бы минимальное количество. Просроченный
// резерв товар уже не занимает, как и в корзине (ListSaleVariants).
const variantInStock = `coalesce(s.on_hand - s.reserved >= p.min_quantity OR (
	s.reserved > 0 AND s.on_hand - s.reserved + (
		SELECT coalesce(sum(r.quantity), 0) FROM stock_reservations r
		WHERE r.tenant_id = v.tenant_id AND r.product_id = v.product_id AND r.variant_id = v.id
		  AND r.status = 'active' AND r.expires_at <= now()
	) >= p.min_quantity
), false)`

// listingTemplate всегда возвращает хотя бы одну строку с общим числом товаров.
// Подробности загружаются только для товаров страницы.
const listingTemplate = `
WITH matched AS MATERIALIZED (
	SELECT p.id, min(v.price_minor) AS price, /*place*/ AS place
	FROM /*from*/
	JOIN product_variants v ON v.tenant_id = p.tenant_id AND v.product_id = p.id
	LEFT JOIN stock s ON s.tenant_id = v.tenant_id AND s.variant_id = v.id
	WHERE p.tenant_id = current_tenant_id() AND p.status = 'active'/*product*//*variant*/
	GROUP BY p.id
), page AS (
	SELECT id, price, row_number() OVER (ORDER BY /*order*/) AS position
	FROM matched ORDER BY /*order*/ LIMIT /*limit*/ OFFSET /*offset*/
)
SELECT t.total, page.id, p.number, p.name_ru, p.name_tg, p.unit, page.price, d.old_price, d.currency, d.several_prices, d.in_stock,
       (SELECT CASE WHEN count(*) = 1 THEN min(o.id::text)::uuid END FROM product_variants o WHERE o.tenant_id = p.tenant_id AND o.product_id = p.id) AS variant_id,
       p.min_quantity
FROM (SELECT count(*) AS total FROM matched) t
LEFT JOIN page ON true
LEFT JOIN products p ON p.tenant_id = current_tenant_id() AND p.id = page.id
LEFT JOIN LATERAL (
	SELECT (array_agg(v.old_price_minor ORDER BY v.price_minor, v.position))[1] AS old_price, min(v.currency_code) AS currency,
	       min(v.price_minor) < max(v.price_minor) AS several_prices, bool_or(/*stock*/) AS in_stock
	FROM product_variants v
	LEFT JOIN stock s ON s.tenant_id = v.tenant_id AND s.variant_id = v.id
	WHERE v.tenant_id = p.tenant_id AND v.product_id = p.id/*variant*/
) d ON true
ORDER BY page.position`

func (l *Listing) loadProducts(ctx context.Context, tx pgx.Tx, sql string, args []any) error {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("list products: %w", err)
	}
	var (
		id                             pgtype.UUID
		number                         pgtype.Int4
		nameRU, nameTG, unit, currency pgtype.Text
		price, oldPrice                pgtype.Int8
		several, inStock               pgtype.Bool
		variantID                      pgtype.UUID
		minQuantity                    pgtype.Numeric
	)
	_, err = pgx.ForEachRow(rows, []any{&l.Total, &id, &number, &nameRU, &nameTG, &unit, &price, &oldPrice, &currency, &several, &inStock, &variantID, &minQuantity}, func() error {
		if !id.Valid { // на этой странице товаров нет
			return nil
		}
		p := ListingProduct{
			ID: id, Number: int(number.Int32), NameRU: nameRU.String, NameTG: nameTG.String, Unit: quantity.Unit(unit.String),
			Price: money.Amount{Minor: price.Int64, Currency: money.Currency(currency.String)}, SeveralPrices: several.Bool, InStock: inStock.Bool,
			VariantID: variantID, MinQuantity: *decimal.FromNumeric(minQuantity),
		}
		if oldPrice.Valid {
			p.OldPrice = &money.Amount{Minor: oldPrice.Int64, Currency: p.Price.Currency}
		}
		l.Products = append(l.Products, p)
		return nil
	})
	if err != nil {
		return fmt.Errorf("list products: %w", err)
	}
	l.Pages = min((l.Total+ListingPage-1)/ListingPage, MaxListingPages)
	return nil
}

func (l *Listing) loadImages(ctx context.Context, q *queries.Queries) error {
	products := make([]Product, len(l.Products))
	for i, p := range l.Products {
		products[i].ID = p.ID
	}
	if err := loadMainImages(ctx, q, products); err != nil {
		return err
	}
	for i, p := range products {
		if len(p.Images) > 0 {
			l.Products[i].ImageID = p.Images[0].ID
		}
	}
	return nil
}

// loadFilters оставляет в схеме значения, которые есть у товаров в продаже.
// Фильтра без значений в ответе нет.
func loadFilters(ctx context.Context, q *queries.Queries, schema []Attribute, branch []pgtype.UUID) ([]Filter, error) {
	if len(schema) == 0 {
		return nil, nil
	}
	ids := make([]pgtype.UUID, len(schema))
	for i, a := range schema {
		ids[i] = a.ID
	}
	rows, err := q.ListFilterValues(ctx, queries.ListFilterValuesParams{CategoryIds: branch, AttributeIds: ids})
	if err != nil {
		return nil, fmt.Errorf("list filter values: %w", err)
	}
	var filters []Filter
	for _, a := range schema {
		f := Filter{Attribute: a}
		options := map[pgtype.UUID]bool{}
		for _, row := range rows {
			if row.AttributeID != a.ID {
				continue
			}
			switch {
			case row.OptionID.Valid:
				options[row.OptionID] = true
			case row.Flag.Valid:
				f.Flags = append(f.Flags, row.Flag.Bool)
			default:
				f.From, f.To = decimal.FromNumeric(row.MinNumber), decimal.FromNumeric(row.MaxNumber)
			}
		}
		f.Options = slices.DeleteFunc(slices.Clone(a.Options), func(o Option) bool { return !options[o.ID] })
		slices.SortFunc(f.Flags, func(a, _ bool) int { // сначала «да»
			if a {
				return -1
			}
			return 1
		})
		if len(f.Options) > 0 || len(f.Flags) > 0 || f.From != nil {
			filters = append(filters, f)
		}
	}
	return filters, nil
}
