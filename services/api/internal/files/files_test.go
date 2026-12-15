package files

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var _ Storage = (*Local)(nil)

func TestValidKey(t *testing.T) {
	for _, key := range []string{
		"a.webp",
		"stores/0190-ab/products/0190-cd/0190-ef/full.webp",
	} {
		if !ValidKey(key) {
			t.Errorf("%q should be valid", key)
		}
	}
	for _, key := range []string{
		"", "a", "/a.webp", "a/../b.webp", "../a.webp", "a//b.webp", "a/./b.webp",
		`a\b.webp`, "A.webp", "a.webp/", "a b.webp", "a.b.webp", "a.webp\x00", "c:/a.webp",
		strings.Repeat("a", 300) + ".webp",
	} {
		if ValidKey(key) {
			t.Errorf("%q should be invalid", key)
		}
	}
}

func newLocal(t *testing.T) (*Local, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "files")
	l, err := NewLocal(dir, "/files/")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, dir
}

func read(t *testing.T, l *Local, key string) string {
	t.Helper()
	f, err := l.Open(key)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLocal(t *testing.T) {
	ctx := context.Background()
	l, dir := newLocal(t)
	key := "stores/s1/products/p1/i1/full.webp"

	if err := l.Put(ctx, key, strings.NewReader("first"), "image/webp"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, l, key); got != "first" {
		t.Fatalf("got %q", got)
	}
	// Повторная запись заменяет файл целиком, временных файлов не остаётся.
	if err := l.Put(ctx, key, strings.NewReader("second"), "image/webp"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, l, key); got != "second" {
		t.Fatalf("got %q", got)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "stores/s1/products/p1/i1"))
	if len(entries) != 1 {
		t.Fatalf("dir has %d entries", len(entries))
	}
	if got := l.URL(key); got != "/files/"+key {
		t.Fatalf("url %q", got)
	}

	other := "stores/s1/products/p1/i2/full.webp"
	if err := l.Put(ctx, other, strings.NewReader("x"), "image/webp"); err != nil {
		t.Fatal(err)
	}
	if err := l.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Open(key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted file: %v", err)
	}
	// Пустой каталог фотографии удалён, каталог товара с другой фотографией - нет.
	if _, err := os.Stat(filepath.Join(dir, "stores/s1/products/p1/i1")); !os.IsNotExist(err) {
		t.Fatalf("empty dir kept: %v", err)
	}
	if got := read(t, l, other); got != "x" {
		t.Fatalf("other file: %q", got)
	}
	if err := l.Delete(ctx, key); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("root dir removed: %v", err)
	}
}

func TestLocalFailedWriteKeepsOld(t *testing.T) {
	ctx := context.Background()
	l, dir := newLocal(t)
	key := "a/b.webp"
	if err := l.Put(ctx, key, strings.NewReader("old"), ""); err != nil {
		t.Fatal(err)
	}
	if err := l.Put(ctx, key, io.MultiReader(strings.NewReader("half"), failing{}), ""); err == nil {
		t.Fatal("expected error")
	}
	if got := read(t, l, key); got != "old" {
		t.Fatalf("got %q", got)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "a")); len(entries) != 1 {
		t.Fatalf("temp file left: %d entries", len(entries))
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("disk full") }

func TestLocalStaysInside(t *testing.T) {
	ctx := context.Background()
	l, dir := newLocal(t)
	outside := filepath.Join(filepath.Dir(dir), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../secret.txt", "a/../../secret.txt", "/etc/passwd"} {
		if err := l.Put(ctx, key, strings.NewReader("x"), ""); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("put %q: %v", key, err)
		}
		if err := l.Delete(ctx, key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("delete %q: %v", key, err)
		}
		if _, err := l.Open(key); !errors.Is(err, ErrNotFound) {
			t.Errorf("open %q: %v", key, err)
		}
	}
	// Ссылка изнутри наружу не открывает чужой файл.
	if err := os.Symlink(outside, filepath.Join(dir, "link.txt")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	if _, err := l.Open("link.txt"); err == nil {
		t.Fatal("symlink outside was opened")
	}
	if got, _ := os.ReadFile(outside); string(got) != "secret" {
		t.Fatal("outside file changed")
	}
}

func TestLocalOpenSkipsDirs(t *testing.T) {
	l, dir := newLocal(t)
	if err := os.MkdirAll(filepath.Join(dir, "d.webp"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Open("d.webp"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("dir opened: %v", err)
	}
}
