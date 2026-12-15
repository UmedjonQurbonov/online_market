package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/photos"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// Photos - фотографии товаров (ADR-008).
type Photos interface {
	Add(ctx context.Context, userID, storeID, productID pgtype.UUID, data []byte) (photos.Image, error)
	Delete(ctx context.Context, userID, storeID, productID, imageID pgtype.UUID) error
	MakeMain(ctx context.Context, storeID, productID, imageID pgtype.UUID) ([]photos.Image, error)
	URLs(storeID, productID, imageID pgtype.UUID) map[string]string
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
	urls := p.URLs(storeID, productID, imageID)
	return imageURLs{Thumb: urls["thumb"], Card: urls["card"], Full: urls["full"]}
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

// handleAddImage принимает файл телом запроса. Тип файла определяется по
// содержимому, Content-Type от браузера не учитывается.
func handleAddImage(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		productID, ok := pathID(w, r, "productId")
		if !ok {
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, images.MaxBytes))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, codeImageTooLarge)
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest)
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

// handleFile отдаёт файл фотографии из локального хранилища. Части пути
// проверяются по отдельности, ключ строится заново: произвольный путь не
// пройдёт. Фотографии товаров публичны (ADR-008), сессия не нужна.
func handleFile(opener FileOpener) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ids [3]pgtype.UUID
		for i, name := range []string{"storeId", "productId", "imageId"} {
			id, ok := pathID(w, r, name)
			if !ok {
				return
			}
			ids[i] = id
		}
		size, ok := strings.CutSuffix(chi.URLParam(r, "file"), ".webp")
		if !ok || !slices.ContainsFunc(images.Sizes, func(s images.Size) bool { return s.Name == size }) || opener == nil {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		f, err := opener.Open(photos.Key(ids[0], ids[1], ids[2], size))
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
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Файл по этому адресу не меняется: новая фотография - новый ID.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeContent(w, r, "", info.ModTime(), f)
	}
}
