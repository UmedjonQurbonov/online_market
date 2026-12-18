package httpapi

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

// maxListingBody вмещает 10 фильтров с 50 значениями.
const maxListingBody = 8 << 10

type publicCategory struct {
	Number       int    `json:"number"`
	ParentNumber *int   `json:"parent_number"`
	NameRU       string `json:"name_ru"`
	NameTG       string `json:"name_tg"`
	HasProducts  bool   `json:"has_products"`
	// Image - фото на витрине, null - значок.
	Image *imageResponse `json:"image"`
}

type publicCategoryList struct {
	Categories []publicCategory `json:"categories"`
}

// handlePublicCategories отдаёт витрине дерево категорий плоским списком.
func handlePublicCategories(catalogs Catalog, p Photos) publicHandler {
	return func(w http.ResponseWriter, r *http.Request, current publicStore) {
		categories, err := catalogs.PublicCategories(r.Context(), current.ID)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		response := publicCategoryList{Categories: make([]publicCategory, len(categories))}
		for i, c := range categories {
			response.Categories[i] = publicCategory{
				Number: c.Number, NameRU: c.NameRU, NameTG: c.NameTG, HasProducts: c.HasProducts,
				Image: categoryImage(p, current.ID, c.Image),
			}
			if c.ParentNumber != 0 {
				response.Categories[i].ParentNumber = &c.ParentNumber
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

type listingRequest struct {
	Search     *string      `json:"search"`
	Category   *int         `json:"category"`
	Sort       catalog.Sort `json:"sort"`
	Page       int          `json:"page"`
	PriceFrom  *string      `json:"price_from"`
	PriceTo    *string      `json:"price_to"`
	InStock    bool         `json:"in_stock"`
	OnSale     bool         `json:"on_sale"`
	Attributes []struct {
		AttributeID string   `json:"attribute_id"`
		OptionIDs   []string `json:"option_ids"`
		Flag        *bool    `json:"flag"`
		From        *string  `json:"from"`
		To          *string  `json:"to"`
	} `json:"attributes"`
}

// query переводит запрос в данные каталога. Любая ошибка - catalog.ErrInvalidListing.
func (l listingRequest) query() (catalog.ListingQuery, error) {
	query := catalog.ListingQuery{Search: l.Search, Sort: l.Sort, Page: l.Page, InStock: l.InStock, OnSale: l.OnSale}
	if l.Category != nil {
		// Ноль означал бы весь каталог.
		if query.Category = *l.Category; query.Category == 0 {
			return query, catalog.ErrNotFound
		}
	}
	for _, price := range []struct {
		text   *string
		target **money.Amount
	}{{l.PriceFrom, &query.PriceFrom}, {l.PriceTo, &query.PriceTo}} {
		if price.text == nil {
			continue
		}
		amount, err := money.ParseFee(*price.text, money.TJS)
		if err != nil {
			return query, catalog.ErrInvalidListing
		}
		*price.target = &amount
	}
	for _, a := range l.Attributes {
		filter := catalog.AttributeFilter{Flag: a.Flag, OptionIDs: make([]pgtype.UUID, len(a.OptionIDs))}
		if filter.AttributeID.Scan(a.AttributeID) != nil {
			return query, catalog.ErrInvalidListing
		}
		for i, id := range a.OptionIDs {
			if filter.OptionIDs[i].Scan(id) != nil {
				return query, catalog.ErrInvalidListing
			}
		}
		for _, bound := range []struct {
			text   *string
			target **decimal.Decimal
		}{{a.From, &filter.From}, {a.To, &filter.To}} {
			if bound.text == nil {
				continue
			}
			number, err := decimal.Parse(*bound.text)
			if err != nil {
				return query, catalog.ErrInvalidListing
			}
			*bound.target = &number
		}
		query.Attributes = append(query.Attributes, filter)
	}
	return query, nil
}

type listingProduct struct {
	Number        int             `json:"number"`
	NameRU        string          `json:"name_ru"`
	NameTG        string          `json:"name_tg"`
	Unit          quantity.Unit   `json:"unit"`
	Image         *imageURLs      `json:"image"`
	Price         string          `json:"price"`
	OldPrice      *string         `json:"old_price"`
	SeveralPrices bool            `json:"several_prices"`
	Currency      money.Currency  `json:"currency"`
	InStock       bool            `json:"in_stock"`
	VariantID     pgtype.UUID     `json:"variant_id"`
	MinQuantity   decimal.Decimal `json:"min_quantity"`
}

type priceRange struct {
	Min string `json:"min"`
	Max string `json:"max"`
}

type listingFilter struct {
	AttributeID pgtype.UUID           `json:"attribute_id"`
	Type        catalog.AttributeType `json:"type"`
	NameRU      string                `json:"name_ru"`
	NameTG      string                `json:"name_tg"`
	UnitRU      string                `json:"unit_ru"`
	UnitTG      string                `json:"unit_tg"`
	Options     []catalog.Option      `json:"options"`
	Flags       []bool                `json:"flags"`
	Min         *decimal.Decimal      `json:"min"`
	Max         *decimal.Decimal      `json:"max"`
}

type listingResponse struct {
	Products []listingProduct `json:"products"`
	Total    int              `json:"total"`
	Pages    int              `json:"pages"`
	Similar  bool             `json:"similar"`
	Price    *priceRange      `json:"price"`
	Filters  []listingFilter  `json:"filters"`
}

// handleListing отдаёт страницу товаров. POST - из-за вложенных фильтров,
// в базу ничего не записывается.
func handleListing(catalogs Catalog, photos Photos) publicHandler {
	return func(w http.ResponseWriter, r *http.Request, current publicStore) {
		var body listingRequest
		if !readJSON(w, r, maxListingBody, &body) {
			return
		}
		query, err := body.query()
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		found, err := catalogs.Listing(r.Context(), current.ID, query)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newListingResponse(found, photos, current.ID))
	}
}

func newListingResponse(l catalog.Listing, photos Photos, storeID pgtype.UUID) listingResponse {
	response := listingResponse{
		Products: make([]listingProduct, len(l.Products)), Total: l.Total, Pages: l.Pages, Similar: l.Similar, Filters: make([]listingFilter, len(l.Filters)),
	}
	if l.PriceMin != nil && l.PriceMax != nil {
		response.Price = &priceRange{Min: l.PriceMin.String(), Max: l.PriceMax.String()}
	}
	for i, p := range l.Products {
		response.Products[i] = listingProduct{
			Number: p.Number, NameRU: p.NameRU, NameTG: p.NameTG, Unit: p.Unit, Price: p.Price.String(), OldPrice: amountText(p.OldPrice),
			SeveralPrices: p.SeveralPrices, Currency: p.Price.Currency, InStock: p.InStock,
			VariantID: p.VariantID, MinQuantity: p.MinQuantity,
		}
		if p.ImageID.Valid {
			urls := urlsOf(photos, storeID, p.ID, p.ImageID)
			response.Products[i].Image = &urls
		}
	}
	for i, f := range l.Filters {
		response.Filters[i] = listingFilter{
			AttributeID: f.ID, Type: f.Type, NameRU: f.NameRU, NameTG: f.NameTG, UnitRU: f.UnitRU, UnitTG: f.UnitTG,
			Options: append([]catalog.Option{}, f.Options...), Flags: append([]bool{}, f.Flags...), // [] вместо null
			Min: f.From, Max: f.To,
		}
	}
	return response
}
