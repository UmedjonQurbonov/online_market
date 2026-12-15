package httpapi

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// maxProductBody вмещает описания на двух языках, значения 50 атрибутов и 100
// вариантов.
const maxProductBody = 256 << 10

type variantResponse struct {
	ID       pgtype.UUID            `json:"id"`
	SKU      string                 `json:"sku"`
	Price    string                 `json:"price"`
	OldPrice *string                `json:"old_price"`
	Currency money.Currency         `json:"currency"`
	Values   []catalog.VariantValue `json:"values"`
	OnHand   decimal.Decimal        `json:"on_hand"`
	Reserved decimal.Decimal        `json:"reserved"`
}

func newVariantResponses(variants []catalog.Variant) []variantResponse {
	responses := make([]variantResponse, len(variants))
	for i, v := range variants {
		responses[i] = variantResponse{
			ID: v.ID, SKU: v.SKU, Price: v.Price.String(), Currency: v.Price.Currency,
			Values: append([]catalog.VariantValue{}, v.Values...), // [] вместо null
			OnHand: v.OnHand, Reserved: v.Reserved,
		}
		if v.OldPrice != nil {
			old := v.OldPrice.String()
			responses[i].OldPrice = &old
		}
	}
	return responses
}

// productSummary - товар в списке.
type productSummary struct {
	ID         pgtype.UUID           `json:"id"`
	CategoryID pgtype.UUID           `json:"category_id"`
	Status     catalog.ProductStatus `json:"status"`
	NameRU     string                `json:"name_ru"`
	NameTG     string                `json:"name_tg"`
	Unit       quantity.Unit         `json:"unit"`
	Variants   []variantResponse     `json:"variants"`
	Translated bool                  `json:"translated"`
}

func newProductSummary(p catalog.Product) productSummary {
	return productSummary{
		ID: p.ID, CategoryID: p.CategoryID, Status: p.Status, NameRU: p.NameRU, NameTG: p.NameTG,
		Unit: p.Quantity.Unit, Variants: newVariantResponses(p.Variants), Translated: p.Translated,
	}
}

type productListResponse struct {
	Products   []productSummary `json:"products"`
	NextCursor *pgtype.UUID     `json:"next_cursor"`
}

type productResponse struct {
	productSummary
	Version       int             `json:"version"`
	DescriptionRU string          `json:"description_ru"`
	DescriptionTG string          `json:"description_tg"`
	MinQuantity   decimal.Decimal `json:"min_quantity"`
	QuantityStep  decimal.Decimal `json:"quantity_step"`
	Values        []catalog.Value `json:"values"`
}

func newProductResponse(p catalog.Product) productResponse {
	values := make([]catalog.Value, len(p.Values))
	for i, v := range p.Values {
		v.OptionIDs = append([]pgtype.UUID{}, v.OptionIDs...) // [] вместо null
		values[i] = v
	}
	return productResponse{
		productSummary: newProductSummary(p), Version: p.Version, DescriptionRU: p.DescriptionRU, DescriptionTG: p.DescriptionTG,
		MinQuantity: p.Quantity.Min, QuantityStep: p.Quantity.Step, Values: values,
	}
}

// handleListProducts отдаёт страницу товаров. Фильтры передаются в адресе.
func handleListProducts(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		query := r.URL.Query()
		filter := catalog.ProductFilter{
			Status: catalog.ProductStatus(query.Get("status")), Search: query.Get("q"), Untranslated: query.Get("untranslated") == "true",
		}
		if filter.Status != "" && !filter.Status.Valid() {
			writeCatalogError(w, catalog.ErrInvalidStatus)
			return
		}
		if id := query.Get("category_id"); id != "" && filter.CategoryID.Scan(id) != nil {
			writeCatalogError(w, catalog.ErrInvalidCategory)
			return
		}
		// Нулевой байт и неверный UTF-8 PostgreSQL не принимает.
		badText := !utf8.ValidString(filter.Search) || strings.ContainsRune(filter.Search, 0)
		if id := query.Get("cursor"); badText || (id != "" && filter.Cursor.Scan(id) != nil) {
			writeError(w, http.StatusBadRequest, codeInvalidRequest)
			return
		}
		products, more, err := catalogs.Products(r.Context(), current.ID, filter)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		response := productListResponse{Products: make([]productSummary, len(products))}
		for i, p := range products {
			response.Products[i] = newProductSummary(p)
		}
		if more {
			response.NextCursor = &products[len(products)-1].ID
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleGetProduct(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "productId")
		if !ok {
			return
		}
		found, err := catalogs.Product(r.Context(), current.ID, id)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newProductResponse(found))
	}
}

type productRequest struct {
	CategoryID    string                `json:"category_id"`
	Status        catalog.ProductStatus `json:"status"`
	NameRU        string                `json:"name_ru"`
	NameTG        string                `json:"name_tg"`
	DescriptionRU string                `json:"description_ru"`
	DescriptionTG string                `json:"description_tg"`
	Unit          quantity.Unit         `json:"unit"`
	MinQuantity   string                `json:"min_quantity"`
	QuantityStep  string                `json:"quantity_step"`
	Variants      []variantRequest      `json:"variants"`
	Values        []valueRequest        `json:"values"`
}

type variantRequest struct {
	ID       *string `json:"id"`
	SKU      string  `json:"sku"`
	Price    string  `json:"price"`
	OldPrice *string `json:"old_price"`
	Values   []struct {
		AttributeID string `json:"attribute_id"`
		OptionID    string `json:"option_id"`
	} `json:"values"`
}

type valueRequest struct {
	AttributeID string   `json:"attribute_id"`
	OptionIDs   []string `json:"option_ids"`
	Number      *string  `json:"number"`
	Flag        *bool    `json:"flag"`
	TextRU      string   `json:"text_ru"`
	TextTG      string   `json:"text_tg"`
}

type updateProductRequest struct {
	Version int `json:"version"`
	productRequest
}

// input переводит запрос в данные каталога. Валюту назначает сервер.
func (p productRequest) input() (catalog.ProductInput, error) {
	input := catalog.ProductInput{
		Status: p.Status, NameRU: p.NameRU, NameTG: p.NameTG, DescriptionRU: p.DescriptionRU, DescriptionTG: p.DescriptionTG,
		Quantity: quantity.Rule{Unit: p.Unit},
	}
	var err error
	if input.CategoryID.Scan(p.CategoryID) != nil {
		return input, catalog.ErrInvalidCategory
	}
	if input.Quantity.Step, err = decimal.Parse(p.QuantityStep); err != nil {
		return input, quantity.ErrInvalidStep
	}
	if input.Quantity.Min, err = decimal.Parse(p.MinQuantity); err != nil {
		return input, quantity.ErrInvalidMin
	}
	for _, v := range p.Variants {
		variant := catalog.Variant{SKU: v.SKU}
		if v.ID != nil && variant.ID.Scan(*v.ID) != nil {
			return input, catalog.ErrInvalidVariants
		}
		if variant.Price, err = money.ParsePrice(v.Price, money.TJS); err != nil {
			return input, err
		}
		if v.OldPrice != nil {
			old, err := money.ParsePrice(*v.OldPrice, money.TJS)
			if err != nil {
				return input, money.ErrInvalidOldPrice
			}
			variant.OldPrice = &old
		}
		for _, v := range v.Values {
			var value catalog.VariantValue
			if value.AttributeID.Scan(v.AttributeID) != nil {
				return input, catalog.ErrSchemaChanged
			}
			if value.OptionID.Scan(v.OptionID) != nil {
				return input, &catalog.ValueError{AttributeID: value.AttributeID, Err: catalog.ErrInvalidValue}
			}
			variant.Values = append(variant.Values, value)
		}
		input.Variants = append(input.Variants, variant)
	}
	for _, v := range p.Values {
		value, err := v.value()
		if err != nil {
			return input, err
		}
		input.Values = append(input.Values, value)
	}
	return input, nil
}

func (v valueRequest) value() (catalog.Value, error) {
	value := catalog.Value{Flag: v.Flag, TextRU: v.TextRU, TextTG: v.TextTG}
	if value.AttributeID.Scan(v.AttributeID) != nil {
		return value, catalog.ErrSchemaChanged
	}
	invalid := &catalog.ValueError{AttributeID: value.AttributeID, Err: catalog.ErrInvalidValue}
	if v.Number != nil {
		number, err := decimal.Parse(*v.Number)
		if err != nil {
			return value, invalid
		}
		value.Number = &number
	}
	for _, text := range v.OptionIDs {
		var id pgtype.UUID
		if id.Scan(text) != nil {
			return value, invalid
		}
		value.OptionIDs = append(value.OptionIDs, id)
	}
	return value, nil
}

func handleCreateProduct(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		var body productRequest
		if !readJSON(w, r, maxProductBody, &body) {
			return
		}
		input, err := body.input()
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		created, err := catalogs.CreateProduct(r.Context(), sessionFrom(r.Context()).userID, current.ID, input)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, newProductResponse(created))
	}
}

func handleUpdateProduct(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "productId")
		if !ok {
			return
		}
		var body updateProductRequest
		if !readJSON(w, r, maxProductBody, &body) {
			return
		}
		input, err := body.input()
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		updated, err := catalogs.UpdateProduct(r.Context(), sessionFrom(r.Context()).userID, current.ID, id, body.Version, input)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newProductResponse(updated))
	}
}

func handleDeleteProduct(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "productId")
		if !ok {
			return
		}
		if err := catalogs.DeleteProduct(r.Context(), sessionFrom(r.Context()).userID, current.ID, id); err != nil {
			writeCatalogError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
