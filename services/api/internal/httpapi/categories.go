package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/plan"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const maxCategoryBody = 4 << 10

// Catalog управляет каталогом магазина.
type Catalog interface {
	Categories(ctx context.Context, storeID pgtype.UUID) ([]catalog.Category, error)
	CreateCategory(ctx context.Context, userID, storeID pgtype.UUID, input catalog.CategoryInput) (catalog.Category, error)
	UpdateCategory(ctx context.Context, userID, storeID, id pgtype.UUID, input catalog.CategoryInput) (catalog.Category, error)
	DeleteCategory(ctx context.Context, userID, storeID, id pgtype.UUID) error

	// ApplyTemplate наполняет пустой каталог.
	ApplyTemplate(ctx context.Context, userID, storeID pgtype.UUID, name string) error

	// Schema возвращает атрибуты категории вместе с унаследованными.
	Schema(ctx context.Context, storeID, categoryID pgtype.UUID) ([]catalog.Attribute, error)
	CreateAttribute(ctx context.Context, userID, storeID, categoryID pgtype.UUID, kind catalog.AttributeType, input catalog.AttributeInput) (catalog.Attribute, error)
	UpdateAttribute(ctx context.Context, userID, storeID, id pgtype.UUID, input catalog.AttributeInput) (catalog.Attribute, error)
	DeleteAttribute(ctx context.Context, userID, storeID, id pgtype.UUID) error

	// PublicCategories и Listing - каталог глазами покупателя. Listing
	// возвращает catalog.ErrNotFound, если категории нет.
	PublicCategories(ctx context.Context, storeID pgtype.UUID) ([]catalog.PublicCategory, error)
	SaleProducts(ctx context.Context, storeID pgtype.UUID) ([]catalog.ProductName, error)
	PublicProduct(ctx context.Context, storeID pgtype.UUID, number int32) (catalog.PublicProduct, error)
	Listing(ctx context.Context, storeID pgtype.UUID, query catalog.ListingQuery) (catalog.Listing, error)

	// Products возвращает страницу товаров и есть ли следующая.
	Products(ctx context.Context, storeID pgtype.UUID, filter catalog.ProductFilter) ([]catalog.Product, bool, error)
	Product(ctx context.Context, storeID, id pgtype.UUID) (catalog.Product, error)
	CreateProduct(ctx context.Context, userID, storeID pgtype.UUID, input catalog.ProductInput) (catalog.Product, error)
	UpdateProduct(ctx context.Context, userID, storeID, id pgtype.UUID, version int, input catalog.ProductInput) (catalog.Product, error)
	DeleteProduct(ctx context.Context, userID, storeID, id pgtype.UUID) error
}

// pgtype.UUID записывает пустое значение в JSON как null.
type categoryResponse struct {
	ID       pgtype.UUID    `json:"id"`
	ParentID pgtype.UUID    `json:"parent_id"`
	NameRU   string         `json:"name_ru"`
	NameTG   string         `json:"name_tg"`
	Image    *imageResponse `json:"image"`
}

func newCategoryResponse(p Photos, storeID pgtype.UUID, c catalog.Category) categoryResponse {
	return categoryResponse{
		ID: c.ID, ParentID: c.ParentID, NameRU: c.NameRU, NameTG: c.NameTG, Image: categoryImage(p, storeID, c.Image),
	}
}

// categoryImage - фото категории для ответа, nil - фото нет.
func categoryImage(p Photos, storeID pgtype.UUID, image *catalog.Image) *imageResponse {
	if image == nil || p == nil {
		return nil
	}
	return &imageResponse{
		ID: image.ID, Width: image.Width, Height: image.Height, URLs: newImageURLs(p.CategoryURLs(storeID, image.ID)),
	}
}

type categoryListResponse struct {
	Categories []categoryResponse `json:"categories"`
}

// handleListCategories отдаёт все категории плоским списком.
func handleListCategories(catalogs Catalog, p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		list, err := catalogs.Categories(r.Context(), current.ID)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		response := categoryListResponse{Categories: []categoryResponse{}} // [] вместо null
		for _, c := range list {
			response.Categories = append(response.Categories, newCategoryResponse(p, current.ID, c))
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleCreateCategory(catalogs Catalog, p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		input, ok := readCategory(w, r)
		if !ok {
			return
		}
		created, err := catalogs.CreateCategory(r.Context(), sessionFrom(r.Context()).userID, current.ID, input)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, newCategoryResponse(p, current.ID, created))
	}
}

func handleUpdateCategory(catalogs Catalog, p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "categoryId")
		if !ok {
			return
		}
		input, ok := readCategory(w, r)
		if !ok {
			return
		}
		updated, err := catalogs.UpdateCategory(r.Context(), sessionFrom(r.Context()).userID, current.ID, id, input)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newCategoryResponse(p, current.ID, updated))
	}
}

func handleDeleteCategory(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "categoryId")
		if !ok {
			return
		}
		if err := catalogs.DeleteCategory(r.Context(), sessionFrom(r.Context()).userID, current.ID, id); err != nil {
			writeCatalogError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleSetCategoryImage принимает файл телом запроса.
func handleSetCategoryImage(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "categoryId")
		if !ok {
			return
		}
		data, ok := readImage(w, r)
		if !ok {
			return
		}
		image, err := p.SetCategoryImage(r.Context(), sessionFrom(r.Context()).userID, current.ID, id, data)
		if err != nil {
			writeImageError(w, "set category image", err)
			return
		}
		writeJSON(w, http.StatusOK, categoryImage(p, current.ID, &catalog.Image{ID: image.ID, Width: image.Width, Height: image.Height}))
	}
}

func handleDeleteCategoryImage(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "categoryId")
		if !ok {
			return
		}
		if err := p.DeleteCategoryImage(r.Context(), sessionFrom(r.Context()).userID, current.ID, id); err != nil {
			writeImageError(w, "delete category image", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// pathID читает ID из пути. Неверный ID - то же, что несуществующий.
func pathID(w http.ResponseWriter, r *http.Request, name string) (id pgtype.UUID, ok bool) {
	if err := id.Scan(chi.URLParam(r, name)); err != nil {
		writeError(w, http.StatusNotFound, codeNotFound)
		return id, false
	}
	return id, true
}

type categoryRequest struct {
	ParentID *string `json:"parent_id"`
	NameRU   string  `json:"name_ru"`
	NameTG   string  `json:"name_tg"`
}

func readCategory(w http.ResponseWriter, r *http.Request) (catalog.CategoryInput, bool) {
	var body categoryRequest
	if !readJSON(w, r, maxCategoryBody, &body) {
		return catalog.CategoryInput{}, false
	}
	input := catalog.CategoryInput{NameRU: body.NameRU, NameTG: body.NameTG}
	if body.ParentID != nil {
		if err := input.ParentID.Scan(*body.ParentID); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidParent)
			return catalog.CategoryInput{}, false
		}
	}
	return input, true
}

type applyTemplateRequest struct {
	Template string `json:"template"`
}

func handleApplyTemplate(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		var body applyTemplateRequest
		if !readJSON(w, r, 1<<10, &body) {
			return
		}
		if err := catalogs.ApplyTemplate(r.Context(), sessionFrom(r.Context()).userID, current.ID, body.Template); err != nil {
			writeCatalogError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// catalogErrors - ответы на ошибки каталога. Остальные ошибки - это 500.
var catalogErrors = []struct {
	err    error
	status int
	code   string
}{
	{catalog.ErrNotFound, http.StatusNotFound, codeNotFound},
	{catalog.ErrInvalidNameRU, http.StatusBadRequest, codeInvalidName},
	{catalog.ErrInvalidNameTG, http.StatusBadRequest, codeInvalidNameTG},
	{catalog.ErrInvalidParent, http.StatusBadRequest, codeInvalidParent},
	{catalog.ErrTooDeep, http.StatusBadRequest, codeCategoryTooDeep},
	{catalog.ErrExists, http.StatusConflict, codeCategoryExists},
	{catalog.ErrNotEmpty, http.StatusConflict, codeCategoryNotEmpty},
	{catalog.ErrHasAttributes, http.StatusConflict, codeCategoryHasAttributes},
	{catalog.ErrLimitReached, http.StatusForbidden, codeCategoryLimitReached},
	{catalog.ErrInvalidTemplate, http.StatusBadRequest, codeInvalidTemplate},
	{catalog.ErrCatalogNotEmpty, http.StatusConflict, codeCatalogNotEmpty},
	{catalog.ErrInvalidType, http.StatusBadRequest, codeInvalidType},
	{catalog.ErrInvalidUnit, http.StatusBadRequest, codeInvalidUnit},
	{catalog.ErrInvalidDecimals, http.StatusBadRequest, codeInvalidDecimals},
	{catalog.ErrInvalidRange, http.StatusBadRequest, codeInvalidRange},
	{catalog.ErrInvalidFilter, http.StatusBadRequest, codeInvalidFilter},
	{catalog.ErrInvalidListing, http.StatusBadRequest, codeInvalidFilter},
	{catalog.ErrInvalidPosition, http.StatusBadRequest, codeInvalidPosition},
	{catalog.ErrInvalidOptions, http.StatusBadRequest, codeInvalidOptions},
	{catalog.ErrAttributeExists, http.StatusConflict, codeAttributeExists},
	{catalog.ErrAttributeLimit, http.StatusForbidden, codeAttributeLimitReached},
	{catalog.ErrOptionInUse, http.StatusConflict, codeOptionInUse},
	{catalog.ErrHasProducts, http.StatusConflict, codeCategoryHasProducts},
	{catalog.ErrInvalidCategory, http.StatusBadRequest, codeInvalidCategory},
	{catalog.ErrInvalidStatus, http.StatusBadRequest, codeInvalidStatus},
	{catalog.ErrInvalidDescription, http.StatusBadRequest, codeInvalidDescription},
	{catalog.ErrInvalidVariants, http.StatusBadRequest, codeInvalidVariants},
	{catalog.ErrInvalidSKU, http.StatusBadRequest, codeInvalidSKU},
	{catalog.ErrSKUTaken, http.StatusConflict, codeSKUTaken},
	{catalog.ErrInvalidValue, http.StatusBadRequest, codeInvalidValue},
	{catalog.ErrValueRequired, http.StatusBadRequest, codeValueRequired},
	{catalog.ErrSchemaChanged, http.StatusConflict, codeSchemaChanged},
	{catalog.ErrProductChanged, http.StatusConflict, codeProductChanged},
	{catalog.ErrProductLimit, http.StatusForbidden, codeProductLimitReached},
	{plan.ErrActiveProducts, http.StatusForbidden, codeActiveProductLimit},
	{quantity.ErrInvalidUnit, http.StatusBadRequest, codeInvalidProductUnit},
	{quantity.ErrInvalidMin, http.StatusBadRequest, codeInvalidMinQuantity},
	{quantity.ErrInvalidStep, http.StatusBadRequest, codeInvalidQuantityStep},
	{money.ErrInvalidPrice, http.StatusBadRequest, codeInvalidPrice},
	{money.ErrInvalidOldPrice, http.StatusBadRequest, codeInvalidOldPrice},
	{catalog.ErrInvalidVariantAttribute, http.StatusBadRequest, codeInvalidVariantAttribute},
	{catalog.ErrVariantAttributeLimit, http.StatusConflict, codeVariantAttributeLimit},
	{catalog.ErrAttributeInUse, http.StatusConflict, codeAttributeInUse},
	{catalog.ErrVariantsNotDistinct, http.StatusBadRequest, codeVariantsNotDistinct},
	{catalog.ErrVariantsWouldMerge, http.StatusConflict, codeVariantsWouldMerge},
	{catalog.ErrUnitInUse, http.StatusConflict, codeUnitInUse},
	{catalog.ErrVariantReserved, http.StatusConflict, codeVariantReserved},
	{catalog.ErrInOrders, http.StatusConflict, codeProductInOrders},
}

func writeCatalogError(w http.ResponseWriter, err error) {
	for _, known := range catalogErrors {
		if errors.Is(err, known.err) {
			response := errorResponse{Code: known.code}
			var valueErr *catalog.ValueError
			if errors.As(err, &valueErr) {
				response.AttributeID = &valueErr.AttributeID
			}
			var limitErr *plan.LimitError
			if errors.As(err, &limitErr) {
				response.Limit = &limitErr.Limit
			}
			writeJSON(w, known.status, response)
			return
		}
	}
	slog.Error("catalog", "error", err)
	writeError(w, http.StatusInternalServerError, codeInternal)
}
