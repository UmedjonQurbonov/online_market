package httpapi

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// maxAttributeBody вмещает 200 вариантов с названиями на двух языках.
const maxAttributeBody = 256 << 10

type attributeResponse struct {
	ID         pgtype.UUID           `json:"id"`
	CategoryID pgtype.UUID           `json:"category_id"`
	Type       catalog.AttributeType `json:"type"`
	NameRU     string                `json:"name_ru"`
	NameTG     string                `json:"name_tg"`
	UnitRU     string                `json:"unit_ru"`
	UnitTG     string                `json:"unit_tg"`
	Decimals   int                   `json:"decimals"`
	Min        *decimal.Decimal      `json:"min"`
	Max        *decimal.Decimal      `json:"max"`
	Required   bool                  `json:"required"`
	Filterable bool                  `json:"filterable"`
	OnCard     bool                  `json:"on_card"`
	Position   int                   `json:"position"`
	Options    []catalog.Option      `json:"options"`
	Products   int                   `json:"product_count"`
	Variants   bool                  `json:"distinguishes_variants"`
}

func newAttributeResponse(a catalog.Attribute) attributeResponse {
	return attributeResponse{
		ID: a.ID, CategoryID: a.CategoryID, Type: a.Type, NameRU: a.NameRU, NameTG: a.NameTG,
		UnitRU: a.UnitRU, UnitTG: a.UnitTG, Decimals: a.Decimals, Min: a.Min, Max: a.Max,
		Required: a.Required, Filterable: a.Filterable, OnCard: a.OnCard, Position: a.Position,
		Options:  append([]catalog.Option{}, a.Options...), // [] вместо null
		Products: a.Products, Variants: a.DistinguishesVariants,
	}
}

type attributeListResponse struct {
	Attributes []attributeResponse `json:"attributes"`
}

// handleListAttributes отдаёт атрибуты товаров категории с унаследованными.
func handleListAttributes(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		categoryID, ok := pathID(w, r, "categoryId")
		if !ok {
			return
		}
		schema, err := catalogs.Schema(r.Context(), current.ID, categoryID)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		response := attributeListResponse{Attributes: []attributeResponse{}}
		for _, a := range schema {
			response.Attributes = append(response.Attributes, newAttributeResponse(a))
		}
		writeJSON(w, http.StatusOK, response)
	}
}

// attributeSettings - то, что можно изменить у созданного атрибута.
type attributeSettings struct {
	NameRU     string            `json:"name_ru"`
	NameTG     string            `json:"name_tg"`
	UnitRU     string            `json:"unit_ru"`
	UnitTG     string            `json:"unit_tg"`
	Decimals   int               `json:"decimals"`
	Min        *string           `json:"min"`
	Max        *string           `json:"max"`
	Required   bool              `json:"required"`
	Filterable bool              `json:"filterable"`
	OnCard     bool              `json:"on_card"`
	Position   int               `json:"position"`
	Options    []attributeOption `json:"options"`
	Variants   bool              `json:"distinguishes_variants"`
}

type attributeOption struct {
	ID     *string `json:"id"`
	NameRU string  `json:"name_ru"`
	NameTG string  `json:"name_tg"`
}

type createAttributeRequest struct {
	Type catalog.AttributeType `json:"type"`
	attributeSettings
}

// input переводит запрос в данные каталога.
func (s attributeSettings) input() (catalog.AttributeInput, error) {
	input := catalog.AttributeInput{
		NameRU: s.NameRU, NameTG: s.NameTG, UnitRU: s.UnitRU, UnitTG: s.UnitTG, Decimals: s.Decimals,
		Required: s.Required, Filterable: s.Filterable, OnCard: s.OnCard, Position: s.Position,
		DistinguishesVariants: s.Variants,
	}
	for _, limit := range []struct {
		text *string
		dst  **decimal.Decimal
	}{{s.Min, &input.Min}, {s.Max, &input.Max}} {
		if limit.text == nil {
			continue
		}
		value, err := decimal.Parse(*limit.text)
		if err != nil {
			return input, catalog.ErrInvalidRange
		}
		*limit.dst = &value
	}
	for _, o := range s.Options {
		option := catalog.Option{NameRU: o.NameRU, NameTG: o.NameTG}
		if o.ID != nil {
			if err := option.ID.Scan(*o.ID); err != nil {
				return input, catalog.ErrInvalidOptions
			}
		}
		input.Options = append(input.Options, option)
	}
	return input, nil
}

func handleCreateAttribute(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		categoryID, ok := pathID(w, r, "categoryId")
		if !ok {
			return
		}
		var body createAttributeRequest
		if !readJSON(w, r, maxAttributeBody, &body) {
			return
		}
		input, err := body.input()
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		created, err := catalogs.CreateAttribute(r.Context(), sessionFrom(r.Context()).userID, current.ID, categoryID, body.Type, input)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, newAttributeResponse(created))
	}
}

func handleUpdateAttribute(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "attributeId")
		if !ok {
			return
		}
		var body attributeSettings
		if !readJSON(w, r, maxAttributeBody, &body) {
			return
		}
		input, err := body.input()
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		updated, err := catalogs.UpdateAttribute(r.Context(), sessionFrom(r.Context()).userID, current.ID, id, input)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newAttributeResponse(updated))
	}
}

func handleDeleteAttribute(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "attributeId")
		if !ok {
			return
		}
		if err := catalogs.DeleteAttribute(r.Context(), sessionFrom(r.Context()).userID, current.ID, id); err != nil {
			writeCatalogError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
