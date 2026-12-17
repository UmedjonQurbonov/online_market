package catalog

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/plan"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const (
	// MaxProducts - лимит на магазин вместе с черновиками и архивом, на любом
	// тарифе. Активные товары ограничивает ещё и тариф: пакет plan.
	MaxProducts = 10_000
	// ProductsPage - сколько товаров на странице списка.
	ProductsPage = 50

	maxProductName = 200
	maxDescription = 5000
	maxSKU         = 40
)

var (
	// ErrInvalidCategory - категории товара нет в этом магазине.
	ErrInvalidCategory = errors.New("catalog: invalid category")
	// ErrInvalidStatus - неизвестный статус товара.
	ErrInvalidStatus = errors.New("catalog: invalid product status")
	// ErrInvalidDescription - описание длиннее 5000 символов или есть только таджикское.
	ErrInvalidDescription = errors.New("catalog: invalid description")
	// ErrInvalidVariants - вариантов нет, их больше MaxVariants или вариант чужой.
	ErrInvalidVariants = errors.New("catalog: invalid variants")
	// ErrInvalidSKU - SKU длиннее 40 символов или с переносом строки.
	ErrInvalidSKU = errors.New("catalog: invalid sku")
	// ErrSKUTaken - SKU уже есть у другого товара магазина.
	ErrSKUTaken = errors.New("catalog: sku is taken")
	// ErrProductChanged - товар сохранил кто-то другой после того, как его открыли.
	ErrProductChanged = errors.New("catalog: product has changed")
	// ErrProductLimit - в магазине уже MaxProducts товаров.
	ErrProductLimit = errors.New("catalog: product limit reached")
	// ErrHasProducts - категорию с товарами удалить нельзя.
	ErrHasProducts = errors.New("catalog: category has products")
	// ErrOptionInUse - вариант выбора указан у товара.
	ErrOptionInUse = errors.New("catalog: option is in use")
	// ErrUnitInUse - единицу нельзя изменить, пока у товара есть остаток или резерв.
	ErrUnitInUse = errors.New("catalog: unit is in use")
	// ErrVariantReserved - вариант с активным резервом удалить нельзя.
	ErrVariantReserved = errors.New("catalog: variant is reserved")
	// ErrInOrders - товар есть в заказе, его можно только убрать в архив.
	ErrInOrders = errors.New("catalog: product is in orders")
)

// ProductStatus - виден ли товар покупателям.
type ProductStatus string

const (
	Draft    ProductStatus = "draft"
	Active   ProductStatus = "active" // единственный статус, который видит покупатель
	Archived ProductStatus = "archived"
)

// Valid сообщает, что такой статус есть.
func (s ProductStatus) Valid() bool { return s == Draft || s == Active || s == Archived }

// Variant - то, что кладут в корзину: артикул и цена.
type Variant struct {
	ID       pgtype.UUID // у нового пуст
	SKU      string      // у нового пустой SKU заменяется номером
	Price    money.Amount
	OldPrice *money.Amount  // цена до скидки
	Values   []VariantValue // значения атрибутов-отличий, по ID атрибута
	// Остаток и резерв только читаются: их меняет пакет stock.
	OnHand, Reserved decimal.Decimal
}

// ProductInput - то, что сотрудник может изменить.
type ProductInput struct {
	CategoryID                   pgtype.UUID
	Status                       ProductStatus
	NameRU, NameTG               string
	DescriptionRU, DescriptionTG string
	Quantity                     quantity.Rule
	Variants                     []Variant
	Values                       []Value
}

// Product - товар магазина. Version растёт при каждом сохранении.
type Product struct {
	ID      pgtype.UUID
	Version int
	Number  int // номер в адресе витрины, в списке не заполняется
	ProductInput
	// Translated - есть таджикское название и, если есть описание, таджикское описание.
	Translated bool
	// Images - фотографии по порядку, первая - главная. В списке товаров - только
	// главная. Меняются отдельно от товара (пакет photos).
	Images []Image
}

// Image - фотография товара, размеры самой большой версии.
type Image struct {
	ID            pgtype.UUID
	Width, Height int32
}

// ProductFilter - отбор в списке. Пустое поле не действует.
type ProductFilter struct {
	Status     ProductStatus
	CategoryID pgtype.UUID // вместе с подкатегориями
	Search     string      // часть названия или SKU
	// Untranslated оставляет товары без таджикского названия или описания.
	Untranslated bool
	Cursor       pgtype.UUID // последний товар предыдущей страницы
}

// Products возвращает страницу товаров без описаний и значений атрибутов, сначала
// новые. more сообщает, что есть следующая страница.
func (s *Service) Products(ctx context.Context, storeID pgtype.UUID, filter ProductFilter) (products []Product, more bool, err error) {
	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		params := queries.ListProductsParams{
			Status: string(filter.Status), Search: strings.TrimSpace(filter.Search), Cursor: filter.Cursor, Untranslated: filter.Untranslated,
			AllCategories: !filter.CategoryID.Valid, CategoryIds: []pgtype.UUID{}, MaxRows: ProductsPage + 1,
		}
		if filter.CategoryID.Valid {
			categories, err := load(ctx, q)
			if err != nil {
				return err
			}
			if _, ok := categories.find(filter.CategoryID); !ok {
				return ErrInvalidCategory
			}
			params.CategoryIds = categories.branch(filter.CategoryID)
		}
		rows, err := q.ListProducts(ctx, params)
		if err != nil {
			return fmt.Errorf("list products: %w", err)
		}
		if more = len(rows) > ProductsPage; more {
			rows = rows[:ProductsPage]
		}
		products = make([]Product, len(rows))
		for i, row := range rows {
			products[i] = Product{ID: row.ID, Translated: row.Translated.Bool, // колонки NOT NULL, NULL не бывает
				ProductInput: ProductInput{
					CategoryID: row.CategoryID, Status: ProductStatus(row.Status), NameRU: row.NameRu, NameTG: row.NameTg,
					Quantity: quantity.Rule{Unit: quantity.Unit(row.Unit)},
				}}
		}
		if err := loadVariants(ctx, q, products); err != nil {
			return err
		}
		return loadMainImages(ctx, q, products)
	})
	return products, more, err
}

// Product возвращает товар со значениями атрибутов из текущей схемы категории.
func (s *Service) Product(ctx context.Context, storeID, id pgtype.UUID) (Product, error) {
	var found Product
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		var err error
		if found, err = loadProduct(ctx, q, id); err != nil {
			return err
		}
		categories, err := load(ctx, q)
		if err != nil {
			return err
		}
		attributes, err := loadAttributes(ctx, q)
		if err != nil {
			return err
		}
		schema := schemaOf(categories, attributes, found.CategoryID)
		// После переноса категории лишние значения хранятся, но не показываются.
		inSchema := func(id pgtype.UUID) bool {
			return slices.ContainsFunc(schema, func(a Attribute) bool { return a.ID == id })
		}
		found.Values = slices.DeleteFunc(found.Values, func(v Value) bool { return !inSchema(v.AttributeID) })
		for i := range found.Variants {
			v := &found.Variants[i]
			v.Values = slices.DeleteFunc(v.Values, func(v VariantValue) bool { return !inSchema(v.AttributeID) })
		}
		return nil
	})
	if err != nil {
		return Product{}, err
	}
	return found, nil
}

// CreateProduct добавляет товар от имени userID.
func (s *Service) CreateProduct(ctx context.Context, userID, storeID pgtype.UUID, input ProductInput) (Product, error) {
	input, err := cleanProduct(input)
	if err != nil {
		return Product{}, err
	}
	created := Product{ProductInput: input}
	err = s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		count, err := q.CountProducts(ctx)
		if err != nil {
			return fmt.Errorf("count products: %w", err)
		}
		if count >= MaxProducts {
			return ErrProductLimit
		}
		if err := checkProduct(ctx, q, categories, &created, nil); err != nil {
			return err
		}
		if input.Status == Active {
			if err := plan.EnforceActiveProducts(ctx, q); err != nil {
				return err
			}
		}
		number, err := q.NextProductNumber(ctx)
		if err != nil {
			return fmt.Errorf("next product number: %w", err)
		}
		row, err := q.CreateProduct(ctx, queries.CreateProductParams{
			Number: number, CategoryID: input.CategoryID, Status: string(input.Status), NameRu: input.NameRU, NameTg: input.NameTG,
			DescriptionRu: input.DescriptionRU, DescriptionTg: input.DescriptionTG, Unit: string(input.Quantity.Unit),
			MinQuantity: decimal.ToNumeric(&input.Quantity.Min), QuantityStep: decimal.ToNumeric(&input.Quantity.Step),
		})
		if err != nil {
			return fmt.Errorf("create product: %w", err)
		}
		created.ID, created.Version, created.Number, created.Translated = row.ID, int(row.Version), int(number), translated(input)
		if err := saveParts(ctx, q, &created, nil); err != nil {
			return err
		}
		changes := map[string]audit.Change{}
		for name, value := range created.fields() {
			changes[name] = audit.Change{New: value}
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.ProductCreate, ObjectID: created.ID, Changes: changes})
	})
	if err != nil {
		return Product{}, err
	}
	return created, nil
}

// UpdateProduct заменяет товар целиком. version - номер, который видел сотрудник:
// если товар успели изменить, возвращается ErrProductChanged.
func (s *Service) UpdateProduct(ctx context.Context, userID, storeID, id pgtype.UUID, version int, input ProductInput) (Product, error) {
	input, err := cleanProduct(input)
	if err != nil {
		return Product{}, err
	}
	updated := Product{ID: id, ProductInput: input}
	err = s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		if err := q.LockProduct(ctx, id); err != nil {
			return fmt.Errorf("lock product: %w", err)
		}
		old, err := loadProduct(ctx, q, id)
		if err != nil {
			return err
		}
		if old.Version != version {
			return ErrProductChanged
		}
		updated.Number = old.Number
		updated.Images = old.Images
		if err := checkStock(ctx, q, old, &updated); err != nil {
			return err
		}
		for i := range updated.Variants {
			v := &updated.Variants[i]
			if j := slices.IndexFunc(old.Variants, func(o Variant) bool { return o.ID == v.ID }); v.ID.Valid && j >= 0 {
				v.OnHand, v.Reserved = old.Variants[j].OnHand, old.Variants[j].Reserved
			}
		}
		if err := checkProduct(ctx, q, categories, &updated, old.Variants); err != nil {
			return err
		}
		// Товар, который уже продаётся, можно менять и сверх лимита: после смены
		// тарифа у магазина может оказаться больше активных товаров.
		if input.Status == Active && old.Status != Active {
			if err := plan.EnforceActiveProducts(ctx, q); err != nil {
				return err
			}
		}
		updated.Version, updated.Translated = old.Version, old.Translated
		before := old.fields()
		if reflect.DeepEqual(before, updated.fields()) {
			return nil
		}
		newVersion, err := q.UpdateProduct(ctx, queries.UpdateProductParams{
			ID: id, CategoryID: input.CategoryID, Status: string(input.Status), NameRu: input.NameRU, NameTg: input.NameTG,
			DescriptionRu: input.DescriptionRU, DescriptionTg: input.DescriptionTG, Unit: string(input.Quantity.Unit),
			MinQuantity: decimal.ToNumeric(&input.Quantity.Min), QuantityStep: decimal.ToNumeric(&input.Quantity.Step),
		})
		if err != nil {
			return fmt.Errorf("update product: %w", err)
		}
		updated.Version = int(newVersion)
		updated.Translated = translated(updated.ProductInput)
		if err := saveParts(ctx, q, &updated, old.Variants); err != nil {
			return err
		}
		changes := map[string]audit.Change{}
		for name, value := range updated.fields() {
			if !reflect.DeepEqual(before[name], value) {
				changes[name] = audit.Change{Old: before[name], New: value}
			}
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.ProductUpdate, ObjectID: id, Changes: changes})
	})
	if err != nil {
		return Product{}, err
	}
	return updated, nil
}

// DeleteProduct удаляет товар с вариантами, значениями атрибутов и
// фотографиями. Файлы фотографий удаляются после фиксации транзакции. Товар,
// который есть в заказе, удалить нельзя.
func (s *Service) DeleteProduct(ctx context.Context, userID, storeID, id pgtype.UUID) error {
	var imageIDs []pgtype.UUID
	err := s.change(ctx, storeID, func(q *queries.Queries, _ tree) error {
		if err := q.LockProduct(ctx, id); err != nil {
			return fmt.Errorf("lock product: %w", err)
		}
		old, err := loadProduct(ctx, q, id)
		if err != nil {
			return err
		}
		// Создание заказа держит товар FOR SHARE, поэтому новый заказ между
		// проверкой и удалением не появится.
		ordered, err := q.ProductHasOrders(ctx, id)
		if err != nil {
			return fmt.Errorf("product orders: %w", err)
		}
		if ordered {
			return ErrInOrders
		}
		if err := checkStock(ctx, q, old, nil); err != nil {
			return err
		}
		for _, image := range old.Images {
			imageIDs = append(imageIDs, image.ID)
		}
		if err := q.DeleteProduct(ctx, id); err != nil {
			return fmt.Errorf("delete product: %w", err)
		}
		changes := map[string]audit.Change{}
		for name, value := range old.fields() {
			changes[name] = audit.Change{Old: value}
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.ProductDelete, ObjectID: id, Changes: changes})
	})
	if err != nil {
		return err
	}
	if len(imageIDs) > 0 && s.imageFiles != nil {
		s.imageFiles.RemoveFiles(context.WithoutCancel(ctx), storeID, id, imageIDs)
	}
	return nil
}

// fields - содержимое товара для сравнения и аудит-лога.
func (p Product) fields() map[string]any {
	type variant struct {
		ID       pgtype.UUID    `json:"id"`
		SKU      string         `json:"sku"`
		Price    string         `json:"price"`
		OldPrice *string        `json:"old_price"`
		Currency money.Currency `json:"currency"`
		Values   []VariantValue `json:"values"`
	}
	variants := make([]variant, len(p.Variants))
	for i, v := range p.Variants {
		variants[i] = variant{ID: v.ID, SKU: v.SKU, Price: v.Price.String(), Currency: v.Price.Currency, Values: v.Values}
		if v.OldPrice != nil {
			old := v.OldPrice.String()
			variants[i].OldPrice = &old
		}
	}
	return map[string]any{
		"category_id": p.CategoryID, "status": p.Status, "name_ru": p.NameRU, "name_tg": p.NameTG,
		"description_ru": p.DescriptionRU, "description_tg": p.DescriptionTG, "unit": p.Quantity.Unit,
		"min_quantity": p.Quantity.Min, "quantity_step": p.Quantity.Step, "variants": variants, "values": p.Values,
	}
}

func translated(p ProductInput) bool {
	return p.NameTG != "" && (p.DescriptionRU == "" || p.DescriptionTG != "")
}

// cleanProduct проверяет всё, для чего не нужна база.
func cleanProduct(input ProductInput) (ProductInput, error) {
	var err error
	if input.NameRU, err = store.CleanLine(input.NameRU, maxProductName); err != nil {
		return input, ErrInvalidNameRU
	}
	if input.NameTG = strings.TrimSpace(input.NameTG); input.NameTG != "" {
		if input.NameTG, err = store.CleanLine(input.NameTG, maxProductName); err != nil {
			return input, ErrInvalidNameTG
		}
	}
	if input.DescriptionRU, err = cleanDescription(input.DescriptionRU); err != nil {
		return input, err
	}
	if input.DescriptionTG, err = cleanDescription(input.DescriptionTG); err != nil {
		return input, err
	}
	if input.DescriptionRU == "" && input.DescriptionTG != "" {
		return input, ErrInvalidDescription
	}
	if !input.Status.Valid() {
		return input, ErrInvalidStatus
	}
	if err := input.Quantity.Validate(); err != nil {
		return input, err
	}
	if len(input.Variants) == 0 || len(input.Variants) > MaxVariants {
		return input, ErrInvalidVariants
	}
	input.Variants = slices.Clone(input.Variants)
	for i := range input.Variants {
		v := &input.Variants[i]
		if v.SKU = strings.TrimSpace(v.SKU); v.SKU != "" {
			if v.SKU, err = store.CleanLine(v.SKU, maxSKU); err != nil {
				return input, ErrInvalidSKU
			}
		}
		if v.OldPrice != nil {
			if err := money.CheckOldPrice(v.Price, *v.OldPrice); err != nil {
				return input, err
			}
		}
	}
	return input, nil
}

// cleanDescription разрешает переносы строк и приводит их к одному виду.
func cleanDescription(text string) (string, error) {
	text = strings.TrimSpace(strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", " ").Replace(text))
	if text == "" {
		return "", nil
	}
	if _, err := store.CleanLine(strings.ReplaceAll(text, "\n", " "), maxDescription); err != nil {
		return "", ErrInvalidDescription
	}
	return text, nil
}

// checkProduct проверяет товар по данным магазина: категорию, значения атрибутов
// и варианты. existing - варианты, которые у товара уже есть.
func checkProduct(ctx context.Context, q *queries.Queries, categories tree, p *Product, existing []Variant) error {
	if _, ok := categories.find(p.CategoryID); !ok {
		return ErrInvalidCategory
	}
	attributes, err := loadAttributes(ctx, q)
	if err != nil {
		return err
	}
	schema := schemaOf(categories, attributes, p.CategoryID)
	if err := loadOptions(ctx, q, schema); err != nil {
		return err
	}
	if p.Values, err = cleanValues(schema, p.Values); err != nil {
		return err
	}
	if err := cleanVariantValues(schema, p.Variants); err != nil {
		return err
	}
	for i := range p.Variants {
		v := &p.Variants[i]
		if v.ID.Valid {
			j := slices.IndexFunc(existing, func(old Variant) bool { return old.ID == v.ID })
			if j < 0 {
				return ErrInvalidVariants
			}
			if v.SKU == "" {
				v.SKU = existing[j].SKU
			}
		}
		if v.SKU == "" {
			if v.SKU, err = freeSKU(ctx, q); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkStock не даёт удалить вариант с активным резервом и сменить единицу,
// пока есть остаток. updated - товар после изменения, nil при удалении. Товар
// заблокирован: резерв и изменение остатка ждут конца транзакции.
func checkStock(ctx context.Context, q *queries.Queries, old Product, updated *Product) error {
	reserved, err := q.ActiveReservationVariants(ctx, old.ID)
	if err != nil {
		return fmt.Errorf("active reservations: %w", err)
	}
	for _, id := range reserved {
		if updated == nil || !slices.ContainsFunc(updated.Variants, func(v Variant) bool { return v.ID == id }) {
			return ErrVariantReserved
		}
	}
	if updated == nil || updated.Quantity.Unit == old.Quantity.Unit {
		return nil
	}
	used, err := q.ProductHasStock(ctx, old.ID)
	if err != nil {
		return fmt.Errorf("product stock: %w", err)
	}
	if used {
		return ErrUnitInUse
	}
	return nil
}

// freeSKU назначает следующий номер, пропуская занятые вручную.
func freeSKU(ctx context.Context, q *queries.Queries) (string, error) {
	for {
		sku, err := q.NextSKU(ctx)
		if err != nil {
			return "", fmt.Errorf("next sku: %w", err)
		}
		taken, err := q.SKUExists(ctx, sku)
		if err != nil {
			return "", fmt.Errorf("check sku: %w", err)
		}
		if !taken {
			return sku, nil
		}
	}
}

// loadProduct возвращает товар с вариантами и всеми сохранёнными значениями.
func loadProduct(ctx context.Context, q *queries.Queries, id pgtype.UUID) (Product, error) {
	row, err := q.GetProduct(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("get product: %w", err)
	}
	one := []Product{{ID: row.ID, Version: int(row.Version), Number: int(row.Number), ProductInput: ProductInput{
		CategoryID: row.CategoryID, Status: ProductStatus(row.Status), NameRU: row.NameRu, NameTG: row.NameTg,
		DescriptionRU: row.DescriptionRu, DescriptionTG: row.DescriptionTg,
		Quantity: quantity.Rule{
			Unit: quantity.Unit(row.Unit), Min: *decimal.FromNumeric(row.MinQuantity), Step: *decimal.FromNumeric(row.QuantityStep),
		},
	}}}
	one[0].Translated = translated(one[0].ProductInput)
	if err := loadVariants(ctx, q, one); err != nil {
		return Product{}, err
	}
	if one[0].Values, err = loadValues(ctx, q, id); err != nil {
		return Product{}, err
	}
	rows, err := q.ListImages(ctx, id)
	if err != nil {
		return Product{}, fmt.Errorf("list images: %w", err)
	}
	for _, row := range rows {
		one[0].Images = append(one[0].Images, Image{ID: row.ID, Width: row.Width, Height: row.Height})
	}
	return one[0], nil
}

// loadMainImages заполняет главную фотографию товаров списка.
func loadMainImages(ctx context.Context, q *queries.Queries, products []Product) error {
	ids := make([]pgtype.UUID, len(products))
	for i, p := range products {
		ids[i] = p.ID
	}
	rows, err := q.MainImages(ctx, ids)
	if err != nil {
		return fmt.Errorf("main images: %w", err)
	}
	for _, row := range rows {
		if i := slices.IndexFunc(products, func(p Product) bool { return p.ID == row.ProductID }); i >= 0 {
			products[i].Images = []Image{{ID: row.ID}}
		}
	}
	return nil
}

// loadVariants заполняет варианты товаров.
func loadVariants(ctx context.Context, q *queries.Queries, products []Product) error {
	index := map[pgtype.UUID]int{}
	ids := make([]pgtype.UUID, len(products))
	for i, p := range products {
		index[p.ID], ids[i] = i, p.ID
	}
	rows, err := q.ListVariants(ctx, ids)
	if err != nil {
		return fmt.Errorf("list variants: %w", err)
	}
	for _, row := range rows {
		v := Variant{
			ID: row.ID, SKU: row.Sku, Price: money.Amount{Minor: row.PriceMinor, Currency: money.Currency(row.CurrencyCode)},
			OnHand: *decimal.FromNumeric(row.OnHand), Reserved: *decimal.FromNumeric(row.Reserved),
		}
		if row.OldPriceMinor.Valid {
			v.OldPrice = &money.Amount{Minor: row.OldPriceMinor.Int64, Currency: v.Price.Currency}
		}
		p := &products[index[row.ProductID]]
		p.Variants = append(p.Variants, v)
	}
	return loadVariantValues(ctx, q, products)
}

// saveParts записывает варианты и значения атрибутов, новым вариантам даёт ID.
// existing - варианты до сохранения.
func saveParts(ctx context.Context, q *queries.Queries, p *Product, existing []Variant) error {
	keep := []pgtype.UUID{}
	renamed := []pgtype.UUID{}
	for _, v := range p.Variants {
		if v.ID.Valid {
			keep = append(keep, v.ID)
			if !slices.ContainsFunc(existing, func(old Variant) bool { return old.ID == v.ID && old.SKU == v.SKU }) {
				renamed = append(renamed, v.ID)
			}
		}
	}
	if err := q.DeleteOtherVariants(ctx, queries.DeleteOtherVariantsParams{ProductID: p.ID, Keep: keep}); err != nil {
		return fmt.Errorf("delete variants: %w", err)
	}
	if len(renamed) > 0 {
		if err := q.FreeVariantSKUs(ctx, queries.FreeVariantSKUsParams{ProductID: p.ID, Ids: renamed}); err != nil {
			return fmt.Errorf("free variant skus: %w", err)
		}
	}
	for i := range p.Variants {
		v := &p.Variants[i]
		var old pgtype.Int8
		if v.OldPrice != nil {
			old = pgtype.Int8{Int64: v.OldPrice.Minor, Valid: true}
		}
		var err error
		if v.ID.Valid {
			err = q.UpdateVariant(ctx, queries.UpdateVariantParams{
				ID: v.ID, ProductID: p.ID, Sku: v.SKU, PriceMinor: v.Price.Minor, OldPriceMinor: old, Position: int32(i),
			})
		} else {
			v.ID, err = q.CreateVariant(ctx, queries.CreateVariantParams{
				ProductID: p.ID, Sku: v.SKU, PriceMinor: v.Price.Minor, OldPriceMinor: old,
				CurrencyCode: string(v.Price.Currency), Position: int32(i),
			})
		}
		if err != nil {
			return fmt.Errorf("save variant: %w", err)
		}
	}
	return saveValues(ctx, q, p.ID, p.Values, p.Variants)
}
