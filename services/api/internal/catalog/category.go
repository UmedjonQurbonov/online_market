// Package catalog управляет каталогом магазина. Права сотрудника проверяет
// вызывающий код.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	// MaxDepth - сколько уровней может быть в дереве. Глубже покупателю трудно
	// найти товар с телефона.
	MaxDepth = 3
	// MaxCategories - лимит на магазин: дерево загружается целиком.
	MaxCategories = 500
)

var (
	// ErrNotFound - такой категории в этом магазине нет.
	ErrNotFound = errors.New("catalog: category not found")
	// ErrInvalidNameRU - русское название обязательно.
	ErrInvalidNameRU = errors.New("catalog: invalid russian name")
	// ErrInvalidNameTG - таджикское название можно не указывать.
	ErrInvalidNameTG = errors.New("catalog: invalid tajik name")
	// ErrInvalidParent - родителя нет, это сама категория или её подкатегория.
	ErrInvalidParent = errors.New("catalog: invalid parent")
	// ErrTooDeep - дерево стало бы глубже MaxDepth.
	ErrTooDeep = errors.New("catalog: category tree is too deep")
	// ErrExists - в этом разделе уже есть категория с таким названием.
	ErrExists = errors.New("catalog: category exists")
	// ErrNotEmpty - у категории есть подкатегории.
	ErrNotEmpty = errors.New("catalog: category has subcategories")
	// ErrLimitReached - в магазине уже MaxCategories категорий.
	ErrLimitReached = errors.New("catalog: category limit reached")
)

// CategoryInput - то, что задаёт сотрудник.
type CategoryInput struct {
	ParentID pgtype.UUID // пусто у категории верхнего уровня
	NameRU   string
	NameTG   string // пусто, если перевода нет
}

// Category - категория магазина.
type Category struct {
	ID     pgtype.UUID
	Number int // в адресе витрины, не меняется
	CategoryInput
	Image *Image // фото на витрине, nil - значок. Меняет пакет photos.
}

// Database открывает транзакцию магазина.
type Database interface {
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
}

// Service работает с каталогом.
type Service struct {
	db         Database
	imageFiles ImageFiles
}

// ImageFiles удаляет файлы фотографий удалённого товара или категории (пакет photos).
type ImageFiles interface {
	RemoveFiles(ctx context.Context, storeID, productID pgtype.UUID, imageIDs []pgtype.UUID)
	RemoveCategoryFiles(ctx context.Context, storeID, imageID pgtype.UUID)
}

// ServiceOption - необязательная зависимость сервиса.
type ServiceOption func(*Service)

// WithImageFiles подключает удаление файлов фотографий. Без него удаляются
// только строки в базе.
func WithImageFiles(f ImageFiles) ServiceOption { return func(s *Service) { s.imageFiles = f } }

// NewService создаёт сервис.
func NewService(db Database, options ...ServiceOption) *Service {
	s := &Service{db: db}
	for _, o := range options {
		o(s)
	}
	return s
}

// Categories возвращает все категории магазина по алфавиту русских названий.
func (s *Service) Categories(ctx context.Context, storeID pgtype.UUID) ([]Category, error) {
	var found tree
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) (err error) {
		found, err = load(ctx, queries.New(tx))
		return err
	})
	return found, err
}

// CreateCategory добавляет категорию от имени userID.
func (s *Service) CreateCategory(ctx context.Context, userID, storeID pgtype.UUID, input CategoryInput) (Category, error) {
	input, err := clean(input)
	if err != nil {
		return Category{}, err
	}
	created := Category{CategoryInput: input}
	err = s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		if len(categories) >= MaxCategories {
			return ErrLimitReached
		}
		if err := categories.checkPlace(created); err != nil {
			return err
		}
		return insertCategory(ctx, q, userID, &created)
	})
	if err != nil {
		return Category{}, err
	}
	return created, nil
}

// insertCategory записывает проверенную категорию и заполняет её ID.
func insertCategory(ctx context.Context, q *queries.Queries, userID pgtype.UUID, c *Category) (err error) {
	number, err := q.NextCategoryNumber(ctx)
	if err != nil {
		return fmt.Errorf("next category number: %w", err)
	}
	c.Number = int(number)
	c.ID, err = q.CreateCategory(ctx, queries.CreateCategoryParams{Number: number, ParentID: c.ParentID, NameRu: c.NameRU, NameTg: c.NameTG})
	if err != nil {
		return fmt.Errorf("create category: %w", err)
	}
	return audit.Record(ctx, q, audit.Entry{
		UserID: userID, Action: audit.CategoryCreate, ObjectID: c.ID,
		Changes: map[string]audit.Change{
			"parent_id": {New: c.ParentID}, "name_ru": {New: c.NameRU}, "name_tg": {New: c.NameTG},
		},
	})
}

// UpdateCategory заменяет названия и место категории. Подкатегории переезжают
// вместе с ней.
func (s *Service) UpdateCategory(ctx context.Context, userID, storeID, id pgtype.UUID, input CategoryInput) (Category, error) {
	input, err := clean(input)
	if err != nil {
		return Category{}, err
	}
	updated := Category{ID: id, CategoryInput: input}
	err = s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		old, ok := categories.find(id)
		if !ok {
			return ErrNotFound
		}
		updated.Image = old.Image
		changes := map[string]audit.Change{}
		if old.ParentID != input.ParentID {
			changes["parent_id"] = audit.Change{Old: old.ParentID, New: input.ParentID}
		}
		if old.NameRU != input.NameRU {
			changes["name_ru"] = audit.Change{Old: old.NameRU, New: input.NameRU}
		}
		if old.NameTG != input.NameTG {
			changes["name_tg"] = audit.Change{Old: old.NameTG, New: input.NameTG}
		}
		if len(changes) == 0 {
			return nil
		}
		if err := categories.checkPlace(updated); err != nil {
			return err
		}
		if old.ParentID != input.ParentID {
			if err := checkMove(ctx, q, categories, updated); err != nil {
				return err
			}
		}
		err := q.UpdateCategory(ctx, queries.UpdateCategoryParams{
			ID: id, ParentID: input.ParentID, NameRu: input.NameRU, NameTg: input.NameTG,
		})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.CategoryUpdate, ObjectID: id, Changes: changes})
	})
	if err != nil {
		return Category{}, err
	}
	return updated, nil
}

// DeleteCategory удаляет категорию без подкатегорий, атрибутов и товаров.
func (s *Service) DeleteCategory(ctx context.Context, userID, storeID, id pgtype.UUID) error {
	var image *Image
	err := s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		old, ok := categories.find(id)
		if !ok {
			return ErrNotFound
		}
		image = old.Image
		if categories.height(id) > 1 {
			return ErrNotEmpty
		}
		attributes, err := loadAttributes(ctx, q)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(attributes, func(a Attribute) bool { return a.CategoryID == id }) {
			return ErrHasAttributes
		}
		if err := q.DeleteCategory(ctx, id); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.CategoryDelete, ObjectID: id,
			Changes: map[string]audit.Change{
				"parent_id": {Old: old.ParentID}, "name_ru": {Old: old.NameRU}, "name_tg": {Old: old.NameTG},
			},
		})
	})
	// Файлы удаляются после фиксации транзакции: при ошибке фото остаётся.
	if err == nil && image != nil && s.imageFiles != nil {
		s.imageFiles.RemoveCategoryFiles(context.WithoutCancel(ctx), storeID, image.ID)
	}
	return err
}

// checkMove проверяет, что на новом месте унаследованные атрибуты не совпадут с
// атрибутами самой категории и её подкатегорий, а варианты товаров не станут
// одинаковыми из-за потерянных отличий.
func checkMove(ctx context.Context, q *queries.Queries, categories tree, moved Category) error {
	attributes, err := loadAttributes(ctx, q)
	if err != nil {
		return err
	}
	after := slices.Clone(categories)
	for i := range after {
		if after[i].ID == moved.ID {
			after[i] = moved
		}
	}
	if err := checkSchemas(after, attributes); err != nil {
		return err
	}
	return checkDistinct(ctx, q, after, attributes, after.branch(moved.ID))
}

// change выполняет fn, пока категории и атрибуты магазина больше никто не меняет.
func (s *Service) change(ctx context.Context, storeID pgtype.UUID, fn func(q *queries.Queries, categories tree) error) error {
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		if err := q.LockCategories(ctx); err != nil {
			return fmt.Errorf("lock categories: %w", err)
		}
		categories, err := load(ctx, q)
		if err != nil {
			return err
		}
		return fn(q, categories)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if known, ok := constraintErrors[pgErr.ConstraintName]; ok {
			return known
		}
	}
	return err
}

// constraintErrors - правила, за которыми следит сама база.
var constraintErrors = map[string]error{
	"categories_name_key":                  ErrExists,
	"products_category_fkey":               ErrHasProducts,
	"product_variants_sku_key":             ErrSKUTaken,
	"product_attribute_values_option_fkey": ErrOptionInUse,
}

// tree - все категории одного магазина.
type tree []Category

func load(ctx context.Context, q *queries.Queries) (tree, error) {
	rows, err := q.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	categories := make(tree, len(rows))
	for i, row := range rows {
		categories[i] = Category{ID: row.ID, Number: int(row.Number), CategoryInput: CategoryInput{ParentID: row.ParentID, NameRU: row.NameRu, NameTG: row.NameTg}}
		if row.ImageID.Valid {
			categories[i].Image = &Image{ID: row.ImageID, Width: row.ImageWidth.Int32, Height: row.ImageHeight.Int32}
		}
	}
	return categories, nil
}

func (t tree) find(id pgtype.UUID) (Category, bool) {
	for _, c := range t {
		if c.ID == id {
			return c, true
		}
	}
	return Category{}, false
}

// branch возвращает ID категории и всех её подкатегорий.
func (t tree) branch(id pgtype.UUID) []pgtype.UUID {
	ids := []pgtype.UUID{id}
	for _, c := range t {
		if c.ParentID == id {
			ids = append(ids, t.branch(c.ID)...)
		}
	}
	return ids
}

// checkPlace проверяет, что c можно поместить под её родителя.
func (t tree) checkPlace(c Category) error {
	depth := 0 // сколько уровней над c
	for id := c.ParentID; id.Valid; depth++ {
		parent, ok := t.find(id)
		if !ok || id == c.ID { // второе - категория оказалась бы внутри самой себя
			return ErrInvalidParent
		}
		id = parent.ParentID
	}
	if depth+t.height(c.ID) > MaxDepth {
		return ErrTooDeep
	}
	return nil
}

// height - сколько уровней занимает категория вместе с подкатегориями. У новой
// категории, ещё без ID, это 1.
func (t tree) height(id pgtype.UUID) int {
	below := 0
	if id.Valid {
		for _, c := range t {
			if c.ParentID == id {
				below = max(below, t.height(c.ID))
			}
		}
	}
	return below + 1
}

func clean(input CategoryInput) (CategoryInput, error) {
	var err error
	input.NameRU, input.NameTG, err = cleanNames(input.NameRU, input.NameTG)
	return input, err
}
