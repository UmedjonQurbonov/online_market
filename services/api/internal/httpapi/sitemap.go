package httpapi

import "net/http"

type sitemapProduct struct {
	Number int    `json:"number"`
	NameRU string `json:"name_ru"`
	NameTG string `json:"name_tg"`
}

type sitemapResponse struct {
	Products []sitemapProduct `json:"products"`
}

// handleSitemap отдаёт все товары в продаже, чтобы витрина составила их адреса.
func handleSitemap(catalogs Catalog) publicHandler {
	return func(w http.ResponseWriter, r *http.Request, current publicStore) {
		products, err := catalogs.SaleProducts(r.Context(), current.ID)
		if err != nil {
			writeCatalogError(w, err)
			return
		}
		response := sitemapResponse{Products: make([]sitemapProduct, len(products))}
		for i, p := range products {
			response.Products[i] = sitemapProduct(p)
		}
		writeJSON(w, http.StatusOK, response)
	}
}
