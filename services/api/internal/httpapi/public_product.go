package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

type publicAttribute struct {
	Type    catalog.AttributeType `json:"type"`
	NameRU  string                `json:"name_ru"`
	NameTG  string                `json:"name_tg"`
	UnitRU  string                `json:"unit_ru"`
	UnitTG  string                `json:"unit_tg"`
	Options []catalog.Option      `json:"options"`
	Number  *decimal.Decimal      `json:"number"`
	Flag    *bool                 `json:"flag"`
	TextRU  string                `json:"text_ru"`
	TextTG  string                `json:"text_tg"`
}

type publicChoice struct {
	NameRU  string           `json:"name_ru"`
	NameTG  string           `json:"name_tg"`
	Options []catalog.Option `json:"options"`
}

type publicVariant struct {
	ID        pgtype.UUID   `json:"id"`
	SKU       string        `json:"sku"`
	Price     string        `json:"price"`
	OldPrice  *string       `json:"old_price"`
	InStock   bool          `json:"in_stock"`
	OptionIDs []pgtype.UUID `json:"option_ids"`
}

type publicProductResponse struct {
	Number        int               `json:"number"`
	Category      int               `json:"category"`
	NameRU        string            `json:"name_ru"`
	NameTG        string            `json:"name_tg"`
	DescriptionRU string            `json:"description_ru"`
	DescriptionTG string            `json:"description_tg"`
	Unit          quantity.Unit     `json:"unit"`
	MinQuantity   decimal.Decimal   `json:"min_quantity"`
	QuantityStep  decimal.Decimal   `json:"quantity_step"`
	Currency      money.Currency    `json:"currency"`
	Images        []imageResponse   `json:"images"`
	Attributes    []publicAttribute `json:"attributes"`
	Choices       []publicChoice    `json:"choices"`
	Variants      []publicVariant   `json:"variants"`
}

// handlePublicProduct отдаёт витрине страницу товара.
func handlePublicProduct(catalogs Catalog, photos Photos) publicHandler {
	return func(w http.ResponseWriter, r *http.Request, current queries.GetPublicStoreBySlugRow) {
		number, err := strconv.ParseUint(chi.URLParam(r, "number"), 10, 31)
		if err != nil {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		found, err := catalogs.PublicProduct(r.Context(), current.ID, int32(number))
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newPublicProductResponse(found, int(number), photos, current.ID))
	}
}

func newPublicProductResponse(p catalog.PublicProduct, number int, photos Photos, storeID pgtype.UUID) publicProductResponse {
	response := publicProductResponse{
		Number: number, Category: p.CategoryNumber, NameRU: p.NameRU, NameTG: p.NameTG, DescriptionRU: p.DescriptionRU, DescriptionTG: p.DescriptionTG,
		Unit: p.Quantity.Unit, MinQuantity: p.Quantity.Min, QuantityStep: p.Quantity.Step, Currency: money.TJS,
		Images: newImageResponses(photos, storeID, p.ID, p.Images), Attributes: make([]publicAttribute, len(p.Attributes)),
		Choices: make([]publicChoice, len(p.Choices)), Variants: make([]publicVariant, len(p.Variants)),
	}
	for i, a := range p.Attributes {
		response.Attributes[i] = publicAttribute{
			Type: a.Type, NameRU: a.NameRU, NameTG: a.NameTG, UnitRU: a.UnitRU, UnitTG: a.UnitTG, Options: append([]catalog.Option{}, a.Options...),
			Number: a.Value.Number, Flag: a.Value.Flag, TextRU: a.Value.TextRU, TextTG: a.Value.TextTG,
		}
	}
	for i, c := range p.Choices {
		response.Choices[i] = publicChoice{NameRU: c.NameRU, NameTG: c.NameTG, Options: c.Options}
	}
	for i, v := range p.Variants {
		response.Variants[i] = publicVariant{
			ID: v.ID, SKU: v.SKU, Price: v.Price.String(), OldPrice: amountText(v.OldPrice), InStock: p.InStock[i], OptionIDs: make([]pgtype.UUID, len(p.Choices)),
		}
		for j, c := range p.Choices {
			response.Variants[i].OptionIDs[j] = v.Option(c.ID)
		}
	}
	return response
}
