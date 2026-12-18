// Package httpapi содержит HTTP-маршруты и обработчики Go API.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const healthTimeout = 2 * time.Second

// Database - то, что нужно маршрутам от базы данных.
type Database interface {
	Ping(ctx context.Context) error
}

// Deps - зависимости маршрутов.
type Deps struct {
	DB          Database
	Stores      StoreFinder
	OTP         OTP
	Accounts    Accounts
	Sessions    ActiveSessions
	StoreAdmin  StoreAdmin
	Catalog     Catalog
	Stock       Stock
	Orders      Orders
	Photos      Photos
	Telegram    Telegram
	Files       FileOpener // nil, если файлы отдаёт само хранилище
	Platform    Platform
	InternalKey string
}

// NewRouter собирает маршруты API. Все, кроме /health, доступны только с ключом
// InternalKey.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(recoverer)
	r.Get("/health", handleHealth(d.DB))
	r.Group(func(r chi.Router) {
		r.Use(requireInternalKey(d.InternalKey))
		r.Get("/public/stores/{slug}", inStorefront(d.Stores, handlePublicStore(d.StoreAdmin, d.Photos)))
		r.Get("/public/stores/{slug}/categories", inStorefront(d.Stores, handlePublicCategories(d.Catalog, d.Photos)))
		r.Post("/public/stores/{slug}/products/search", inStorefront(d.Stores, handleListing(d.Catalog, d.Photos)))
		r.Get("/public/stores/{slug}/products/{number}", inStorefront(d.Stores, handlePublicProduct(d.Catalog, d.Photos)))
		r.Post("/public/stores/{slug}/cart", inStorefront(d.Stores, handleQuoteCart(d.Orders, d.Photos)))
		r.Get("/public/stores/{slug}/sitemap", inPublicStore(d.Stores, handleSitemap(d.Catalog)))
		r.Post("/public/stores/{slug}/orders", inPublicStore(d.Stores, handleCreateOrder(d.Orders, d.Photos)))
		// Не через inPublicStore: страница статуса работает и у заблокированного магазина.
		r.Get("/public/stores/{slug}/order", handleOrderStatus(d.Orders, d.Photos))
		r.Get("/files/stores/{storeId}/products/{productId}/{imageId}/{file}", handleFile(d.Files, productFile))
		r.Get("/files/stores/{storeId}/logo/{imageId}/{file}", handleFile(d.Files, logoFile))
		r.Get("/files/stores/{storeId}/banners/{imageId}/{file}", handleFile(d.Files, bannerFile))
		r.Get("/files/stores/{storeId}/categories/{imageId}/{file}", handleFile(d.Files, categoryFile))
		r.Post("/auth/otp", handleSendOTP(d.OTP))
		r.Get("/auth/telegram", handleLoginBot(d.Telegram))
		r.Post("/auth/login", handleLogin(d.Accounts))
		r.Post("/auth/password", handleSetPassword(d.Accounts))
		r.Post("/platform/login", handlePlatformLogin(d.Platform))

		r.Group(func(r chi.Router) {
			r.Use(requireSession(d.Sessions))
			r.Get("/auth/session", handleGetSession(d.Sessions))
			r.Delete("/auth/session", handleDeleteSession(d.Sessions))

			r.Get("/admin/stores", handleListStores(d.StoreAdmin))
			r.Post("/admin/stores", handleCreateStore(d.StoreAdmin))
			r.Get("/admin/stores/{storeId}", inStore(d.StoreAdmin, store.ViewStore, handleGetStore))
			r.Patch("/admin/stores/{storeId}", inStore(d.StoreAdmin, store.EditSettings, handleUpdateStore(d.StoreAdmin)))
			r.Get("/admin/stores/{storeId}/checkout-settings", inStore(d.StoreAdmin, store.ViewStore, handleGetCheckoutSettings(d.StoreAdmin)))
			r.Put("/admin/stores/{storeId}/checkout-settings", inStore(d.StoreAdmin, store.EditSettings, handleSaveCheckoutSettings(d.StoreAdmin)))
			r.Get("/admin/stores/{storeId}/branding", inStore(d.StoreAdmin, store.ViewStore, handleGetBranding(d.StoreAdmin, d.Photos)))
			r.Put("/admin/stores/{storeId}/branding", inStore(d.StoreAdmin, store.EditSettings, handleSaveColors(d.StoreAdmin, d.Photos)))
			r.Put("/admin/stores/{storeId}/logo", inStore(d.StoreAdmin, store.EditSettings, handleSetLogo(d.Photos)))
			r.Delete("/admin/stores/{storeId}/logo", inStore(d.StoreAdmin, store.EditSettings, handleDeleteLogo(d.Photos)))
			r.Put("/admin/stores/{storeId}/sale", inStore(d.StoreAdmin, store.EditSettings, handleSetSale(d.StoreAdmin, d.Photos)))
			r.Post("/admin/stores/{storeId}/banners", inStore(d.StoreAdmin, store.EditSettings, handleAddBanner(d.Photos)))
			r.Delete("/admin/stores/{storeId}/banners/{bannerId}", inStore(d.StoreAdmin, store.EditSettings, handleDeleteBanner(d.Photos)))

			const publication = "/admin/stores/{storeId}/publication"
			r.Get(publication, inStore(d.StoreAdmin, store.ViewStore, handleGetPublication(d.StoreAdmin)))
			r.Put(publication, inStore(d.StoreAdmin, store.EditSettings, handleSetPublished(d.StoreAdmin, true)))
			r.Delete(publication, inStore(d.StoreAdmin, store.EditSettings, handleSetPublished(d.StoreAdmin, false)))
			r.Post("/admin/stores/{storeId}/previews", inStore(d.StoreAdmin, store.EditSettings, handleCreatePreview(d.StoreAdmin)))

			const categories = "/admin/stores/{storeId}/categories"
			r.Get(categories, inStore(d.StoreAdmin, store.ViewStore, handleListCategories(d.Catalog, d.Photos)))
			r.Post(categories, inStore(d.StoreAdmin, store.EditCatalog, handleCreateCategory(d.Catalog, d.Photos)))
			r.Put(categories+"/{categoryId}", inStore(d.StoreAdmin, store.EditCatalog, handleUpdateCategory(d.Catalog, d.Photos)))
			r.Put(categories+"/{categoryId}/image", inStore(d.StoreAdmin, store.EditCatalog, handleSetCategoryImage(d.Photos)))
			r.Delete(categories+"/{categoryId}/image", inStore(d.StoreAdmin, store.EditCatalog, handleDeleteCategoryImage(d.Photos)))
			r.Delete(categories+"/{categoryId}", inStore(d.StoreAdmin, store.EditCatalog, handleDeleteCategory(d.Catalog)))

			r.Get(categories+"/{categoryId}/attributes", inStore(d.StoreAdmin, store.ViewStore, handleListAttributes(d.Catalog)))
			r.Post(categories+"/{categoryId}/attributes", inStore(d.StoreAdmin, store.EditCatalog, handleCreateAttribute(d.Catalog)))
			r.Post("/admin/stores/{storeId}/catalog-template", inStore(d.StoreAdmin, store.EditCatalog, handleApplyTemplate(d.Catalog)))
			const attribute = "/admin/stores/{storeId}/attributes/{attributeId}"
			r.Put(attribute, inStore(d.StoreAdmin, store.EditCatalog, handleUpdateAttribute(d.Catalog)))
			r.Delete(attribute, inStore(d.StoreAdmin, store.EditCatalog, handleDeleteAttribute(d.Catalog)))

			const products = "/admin/stores/{storeId}/products"
			r.Get(products, inStore(d.StoreAdmin, store.ViewStore, handleListProducts(d.Catalog, d.Photos)))
			r.Post(products, inStore(d.StoreAdmin, store.EditCatalog, handleCreateProduct(d.Catalog, d.Photos)))
			r.Get(products+"/{productId}", inStore(d.StoreAdmin, store.ViewStore, handleGetProduct(d.Catalog, d.Photos)))
			r.Put(products+"/{productId}", inStore(d.StoreAdmin, store.EditCatalog, handleUpdateProduct(d.Catalog, d.Photos)))
			r.Delete(products+"/{productId}", inStore(d.StoreAdmin, store.EditCatalog, handleDeleteProduct(d.Catalog)))
			r.Put("/admin/stores/{storeId}/variants/{variantId}/stock", inStore(d.StoreAdmin, store.EditCatalog, handleSetStock(d.Stock)))
			r.Post(products+"/{productId}/images", inStore(d.StoreAdmin, store.EditCatalog, handleAddImage(d.Photos)))
			r.Delete(products+"/{productId}/images/{imageId}", inStore(d.StoreAdmin, store.EditCatalog, handleDeleteImage(d.Photos)))
			r.Post(products+"/{productId}/images/{imageId}/main", inStore(d.StoreAdmin, store.EditCatalog, handleMakeImageMain(d.Photos)))

			r.Get("/admin/stores/{storeId}/overview", inStore(d.StoreAdmin, store.ViewStats, handleGetOverview(d.Orders)))

			const orders = "/admin/stores/{storeId}/orders"
			r.Get(orders, inStore(d.StoreAdmin, store.ManageOrders, handleListOrders(d.Orders)))
			r.Get(orders+"/{orderId}", inStore(d.StoreAdmin, store.ManageOrders, handleGetOrder(d.Orders)))
			r.Post(orders+"/{orderId}/status", inStore(d.StoreAdmin, store.ManageOrders, handleSetOrderStatus(d.Orders)))
			r.Get("/admin/stores/{storeId}/customers", inStore(d.StoreAdmin, store.ManageOrders, handleListCustomers(d.Orders)))

			const telegram = "/admin/stores/{storeId}/telegram"
			r.Get(telegram, inStore(d.StoreAdmin, store.ManageOrders, handleGetTelegram(d.Telegram)))
			r.Post(telegram, inStore(d.StoreAdmin, store.ManageOrders, handleConnectTelegram(d.Telegram)))
			r.Delete(telegram, inStore(d.StoreAdmin, store.ManageOrders, handleDisconnectTelegram(d.Telegram)))
		})

		r.Group(func(r chi.Router) {
			r.Use(requireSession(d.Platform))
			r.Get("/platform/session", handleGetSession(d.Platform))
			r.Delete("/platform/session", handleDeleteSession(d.Platform))
		})
	})
	return r
}

type healthResponse struct {
	Status string `json:"status"`
}

// handleHealth сообщает, готов ли API работать: отвечает ли PostgreSQL.
// Причина сбоя попадает только в лог, а не в ответ.
func handleHealth(db Database) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()

		w.Header().Set("Cache-Control", "no-store")
		if err := db.Ping(ctx); err != nil {
			slog.Error("health check: database unavailable", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
	}
}

// Коды ошибок API. Текст для пользователя выбирает frontend на нужном языке.
const (
	codeNotFound           = "not_found"
	codeInternal           = "internal"
	codeInvalidInternalKey = "invalid_internal_key"
	codeInvalidRequest     = "invalid_request"
	codeInvalidPhone       = "invalid_phone"
	codeUnsupportedCountry = "unsupported_country"
	codeInvalidCode        = "invalid_code"
	codeSMSUnavailable     = "sms_unavailable"
	codeTooManyRequests    = "too_many_requests"
	codeUnauthenticated    = "unauthenticated"
	codeInvalidCSRFToken   = "invalid_csrf_token"
	codeForbidden          = "forbidden"
	codeStoreInactive      = "store_inactive"
	codeInvalidName        = "invalid_name"
	codeInvalidSlug        = "invalid_slug"
	codeSlugTaken          = "slug_taken"
	codeStoreLimitReached  = "store_limit_reached"
	codeStoreNotReady      = "store_not_ready"

	codeInvalidNameTG        = "invalid_name_tg"
	codeInvalidParent        = "invalid_parent"
	codeCategoryTooDeep      = "category_too_deep"
	codeCategoryExists       = "category_exists"
	codeCategoryNotEmpty     = "category_not_empty"
	codeCategoryLimitReached = "category_limit_reached"

	codeCategoryHasAttributes = "category_has_attributes"
	codeInvalidTemplate       = "invalid_template"
	codeCatalogNotEmpty       = "catalog_not_empty"
	codeInvalidType           = "invalid_type"
	codeInvalidUnit           = "invalid_unit"
	codeInvalidDecimals       = "invalid_decimals"
	codeInvalidRange          = "invalid_range"
	codeInvalidFilter         = "invalid_filter"
	codeInvalidPosition       = "invalid_position"
	codeInvalidOptions        = "invalid_options"
	codeAttributeExists       = "attribute_exists"
	codeAttributeLimitReached = "attribute_limit_reached"

	codeOptionInUse         = "option_in_use"
	codeCategoryHasProducts = "category_has_products"
	codeInvalidCategory     = "invalid_category"
	codeInvalidStatus       = "invalid_status"
	codeInvalidDescription  = "invalid_description"
	codeInvalidVariants     = "invalid_variants"
	codeInvalidSKU          = "invalid_sku"
	codeSKUTaken            = "sku_taken"
	codeInvalidValue        = "invalid_value"
	codeValueRequired       = "value_required"
	codeSchemaChanged       = "schema_changed"
	codeProductChanged      = "product_changed"
	codeProductLimitReached = "product_limit_reached"
	codeInvalidProductUnit  = "invalid_product_unit"
	codeInvalidMinQuantity  = "invalid_min_quantity"
	codeInvalidQuantityStep = "invalid_quantity_step"
	codeInvalidPrice        = "invalid_price"
	codeInvalidOldPrice     = "invalid_old_price"

	codeInvalidVariantAttribute = "invalid_variant_attribute"
	codeVariantAttributeLimit   = "variant_attribute_limit_reached"
	codeAttributeInUse          = "attribute_in_use"
	codeVariantsNotDistinct     = "variants_not_distinct"
	codeVariantsWouldMerge      = "variants_would_merge"

	codeInvalidStock       = "invalid_stock"
	codeStockChanged       = "stock_changed"
	codeStockBelowReserved = "stock_below_reserved"
	codeUnitInUse          = "unit_in_use"
	codeVariantReserved    = "variant_reserved"
	codeProductInOrders    = "product_in_orders"
	codeInvalidImage       = "invalid_image"
	codeImageTooLarge      = "image_too_large"
	codeImageLimitReached  = "image_limit_reached"
	codeActiveProductLimit = "active_product_limit_reached"

	codeInvalidPickupAddress = "invalid_pickup_address"
	codeInvalidDeliveryPrice = "invalid_delivery_price"
	codeInvalidDeliveryTerms = "invalid_delivery_terms"
	codeInvalidColor         = "invalid_color"
	codeInvalidSaleEnd       = "invalid_sale_end"
	codeInvalidCart          = "invalid_cart"
	codeInvalidComment       = "invalid_comment"
	codeInvalidAddress       = "invalid_address"
	codeConsentRequired      = "consent_required"
	codeIdempotencyConflict  = "idempotency_conflict"
	codeInvalidReason        = "invalid_reason"
	codeOrderChanged         = "order_changed"
	codeLinkExpired          = "link_expired"
	codeNotEnoughStock       = "not_enough_stock"
	codeInvalidCredentials   = "invalid_credentials"
	codeWeakPassword         = "weak_password"
	codeTelegramUnavailable  = "telegram_unavailable"
)

type errorResponse struct {
	Code string `json:"code"`
	// Атрибут с неверным значением, только у ошибок в значениях товара.
	AttributeID *pgtype.UUID `json:"attribute_id,omitempty"`
	// Лимит тарифа, только у active_product_limit_reached.
	Limit *int `json:"limit,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorResponse{Code: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write response", "error", err)
	}
}
