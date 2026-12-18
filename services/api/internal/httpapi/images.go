package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/photos"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// Photos - фотографии товаров и логотип магазина (ADR-008).
type Photos interface {
	Add(ctx context.Context, userID, storeID, productID pgtype.UUID, data []byte) (photos.Image, error)
	Delete(ctx context.Context, userID, storeID, productID, imageID pgtype.UUID) error
	MakeMain(ctx context.Context, storeID, productID, imageID pgtype.UUID) ([]photos.Image, error)
	URLs(storeID, productID, imageID pgtype.UUID) map[string]string
	SetLogo(ctx context.Context, userID, storeID pgtype.UUID, data []byte) (store.Branding, error)
	DeleteLogo(ctx context.Context, userID, storeID pgtype.UUID) error
	LogoURLs(storeID, logoID pgtype.UUID) map[string]string
	AddBanner(ctx context.Context, userID, storeID pgtype.UUID, data []byte) (store.Branding, error)
	DeleteBanner(ctx context.Context, userID, storeID, bannerID pgtype.UUID) (store.Branding, error)
	BannerURLs(storeID, bannerID pgtype.UUID) map[string]string
	SetCategoryImage(ctx context.Context, userID, storeID, categoryID pgtype.UUID, data []byte) (photos.Image, error)
	DeleteCategoryImage(ctx context.Context, userID, storeID, categoryID pgtype.UUID) error
	CategoryURLs(storeID, imageID pgtype.UUID) map[string]string
}

// FileOpener отдаёт файлы локального хранилища. В production браузер берёт
// файлы из хранилища напрямую, и маршрут /files не нужен.
type FileOpener interface {
	Open(key string) (*os.File, error)
}

type imageURLs struct {
	Thumb string `json:"thumb"`
	Card  string `json:"card"`
	Full  string `json:"full"`
	Share string `json:"share"`
}

type imageResponse struct {
	ID     pgtype.UUID `json:"id"`
	Width  int32       `json:"width"`
	Height int32       `json:"height"`
	URLs   imageURLs   `json:"urls"`
}

type imageListResponse struct {
	Images []imageResponse `json:"images"`
}

func urlsOf(p Photos, storeID, productID, imageID pgtype.UUID) imageURLs {
	if p == nil {
		return imageURLs{}
	}
	return newImageURLs(p.URLs(storeID, productID, imageID))
}

func newImageURLs(urls map[string]string) imageURLs {
	return imageURLs{Thumb: urls["thumb"], Card: urls["card"], Full: urls["full"], Share: urls["share"]}
}

func newImageResponses(p Photos, storeID, productID pgtype.UUID, list []catalog.Image) []imageResponse {
	responses := make([]imageResponse, len(list))
	for i, image := range list {
		responses[i] = imageResponse{
			ID: image.ID, Width: image.Width, Height: image.Height, URLs: urlsOf(p, storeID, productID, image.ID),
		}
	}
	return responses
}

var imageErrors = []struct {
	err    error
	status int
	code   string
}{
	{photos.ErrNotFound, http.StatusNotFound, codeNotFound},
	{photos.ErrLimit, http.StatusConflict, codeImageLimitReached},
	{images.ErrInvalid, http.StatusBadRequest, codeInvalidImage},
	{images.ErrTooLarge, http.StatusRequestEntityTooLarge, codeImageTooLarge},
}

func writeImageError(w http.ResponseWriter, action string, err error) {
	for _, known := range imageErrors {
		if errors.Is(err, known.err) {
			writeError(w, known.status, known.code)
			return
		}
	}
	slog.Error(action, "error", err)
	writeError(w, http.StatusInternalServerError, codeInternal)
}

// readImage читает файл из тела запроса. Тип файла определяется по содержимому,
// Content-Type от браузера не учитывается.
func readImage(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, images.MaxBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, codeImageTooLarge)
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
		return nil, false
	}
	return data, true
}

// handleAddImage принимает файл телом запроса.
func handleAddImage(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		productID, ok := pathID(w, r, "productId")
		if !ok {
			return
		}
		data, ok := readImage(w, r)
		if !ok {
			return
		}
		image, err := p.Add(r.Context(), sessionFrom(r.Context()).userID, current.ID, productID, data)
		if err != nil {
			writeImageError(w, "add image", err)
			return
		}
		writeJSON(w, http.StatusCreated, imageResponse{
			ID: image.ID, Width: image.Width, Height: image.Height, URLs: urlsOf(p, current.ID, productID, image.ID),
		})
	}
}

func handleDeleteImage(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		productID, ok := pathID(w, r, "productId")
		if !ok {
			return
		}
		imageID, ok := pathID(w, r, "imageId")
		if !ok {
			return
		}
		if err := p.Delete(r.Context(), sessionFrom(r.Context()).userID, current.ID, productID, imageID); err != nil {
			writeImageError(w, "delete image", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleMakeImageMain ставит фотографию первой и возвращает новый порядок.
func handleMakeImageMain(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		productID, ok := pathID(w, r, "productId")
		if !ok {
			return
		}
		imageID, ok := pathID(w, r, "imageId")
		if !ok {
			return
		}
		list, err := p.MakeMain(r.Context(), current.ID, productID, imageID)
		if err != nil {
			writeImageError(w, "make image main", err)
			return
		}
		converted := make([]catalog.Image, len(list))
		for i, image := range list {
			converted[i] = catalog.Image{ID: image.ID, Width: image.Width, Height: image.Height}
		}
		writeJSON(w, http.StatusOK, imageListResponse{Images: newImageResponses(p, current.ID, productID, converted)})
	}
}

// fileKey строит ключ файла из частей пути или отвечает 404.
type fileKey func(w http.ResponseWriter, r *http.Request, size images.Size) (string, bool)

func productFile(w http.ResponseWriter, r *http.Request, size images.Size) (string, bool) {
	ids, ok := pathIDs(w, r, "storeId", "productId", "imageId")
	if !ok {
		return "", false
	}
	return photos.Key(ids[0], ids[1], ids[2], size), true
}

func logoFile(w http.ResponseWriter, r *http.Request, size images.Size) (string, bool) {
	ids, ok := pathIDs(w, r, "storeId", "imageId")
	if !ok {
		return "", false
	}
	return photos.LogoKey(ids[0], ids[1], size), true
}

func bannerFile(w http.ResponseWriter, r *http.Request, size images.Size) (string, bool) {
	ids, ok := pathIDs(w, r, "storeId", "imageId")
	if !ok {
		return "", false
	}
	return photos.BannerKey(ids[0], ids[1], size), true
}

func categoryFile(w http.ResponseWriter, r *http.Request, size images.Size) (string, bool) {
	ids, ok := pathIDs(w, r, "storeId", "imageId")
	if !ok {
		return "", false
	}
	return photos.CategoryKey(ids[0], ids[1], size), true
}

func pathIDs(w http.ResponseWriter, r *http.Request, names ...string) ([]pgtype.UUID, bool) {
	ids := make([]pgtype.UUID, len(names))
	for i, name := range names {
		var ok bool
		if ids[i], ok = pathID(w, r, name); !ok {
			return nil, false
		}
	}
	return ids, true
}

// handleFile отдаёт файл из локального хранилища. Части пути проверяются по
// отдельности, ключ строится заново: произвольный путь не пройдёт. Фотографии
// и логотипы публичны (ADR-008), сессия не нужна.
func handleFile(opener FileOpener, key fileKey) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		file := chi.URLParam(r, "file")
		i := slices.IndexFunc(images.Sizes, func(s images.Size) bool { return s.File() == file })
		if i < 0 || opener == nil {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		size := images.Sizes[i]
		name, ok := key(w, r, size)
		if !ok {
			return
		}
		f, err := opener.Open(name)
		if errors.Is(err, files.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		if err != nil {
			slog.Error("open file", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			slog.Error("stat file", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		w.Header().Set("Content-Type", size.ContentType())
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Файл по этому адресу не меняется: новая фотография - новый ID.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeContent(w, r, "", info.ModTime(), f)
	}
}
