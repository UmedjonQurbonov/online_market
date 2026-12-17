package photos

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/outbox"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

// flaky удаляет не всё: пока broken, файл full остаётся.
type flaky struct {
	files.Storage
	broken  bool
	deleted []string
}

func (f *flaky) Delete(_ context.Context, key string) error {
	if f.broken && key[len(key)-9:] == "full.webp" {
		return errors.New("storage is down")
	}
	f.deleted = append(f.deleted, key)
	return nil
}

// Файл, который не удалось удалить, удаляется позже через очередь событий.
func TestFilesAreDeletedLater(t *testing.T) {
	db := testdb.New(t)
	var storeID pgtype.UUID
	if err := db.Owner.QueryRow(t.Context(), "INSERT INTO stores (slug, name) VALUES ('store-a', 'A') RETURNING id").Scan(&storeID); err != nil {
		t.Fatal(err)
	}
	storage := &flaky{broken: true}
	s := NewService(db.App, storage, nil)
	all := keys(func(size images.Size) string { return Key(storeID, storeID, storeID, size) })
	s.RemoveFiles(t.Context(), storeID, storeID, []pgtype.UUID{storeID})
	if len(storage.deleted) != len(all)-1 {
		t.Fatalf("deleted %v of %v", storage.deleted, all)
	}

	storage.broken = false
	ctx, cancel := context.WithCancel(t.Context())
	outbox.NewWorker(db.App, map[outbox.Kind]outbox.Handler{FilesDelete: func(ctx context.Context, e outbox.Event) (outbox.Finish, error) {
		defer cancel()
		return s.HandleFilesDelete(ctx, e)
	}}).Run(ctx)
	slices.Sort(all)
	slices.Sort(storage.deleted)
	if !slices.Equal(storage.deleted, all) {
		t.Errorf("deleted %v, want %v", storage.deleted, all)
	}
	var status string
	if err := db.Owner.QueryRow(t.Context(), "SELECT string_agg(status, ',') FROM outbox").Scan(&status); err != nil || status != "done" {
		t.Errorf("event: %s, %v", status, err)
	}
}
