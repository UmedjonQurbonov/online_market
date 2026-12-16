package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

var _ Storage = (*S3)(nil)

// fakeS3 хранит файлы в памяти и проверяет только то, что важно драйверу.
// Настоящую подпись проверяет хранилище из infra/production/compose.local.yaml.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string]string
	headers map[string]http.Header
	status  int // если не 0, все запросы завершаются с ним
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=access/") {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	switch r.Method {
	case http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		f.objects[r.URL.Path], f.headers[r.URL.Path] = string(body), r.Header
		w.Header().Set("ETag", `"x"`)
	case http.MethodDelete:
		delete(f.objects, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func newS3(t *testing.T) (*S3, *fakeS3) {
	t.Helper()
	fake := &fakeS3{objects: map[string]string{}, headers: map[string]http.Header{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	s, err := NewS3(S3Settings{Endpoint: server.URL, Region: "auto", Bucket: "photos", AccessKey: "access", SecretKey: "top-secret"}, "https://files.example/")
	if err != nil {
		t.Fatal(err)
	}
	return s, fake
}

func TestS3(t *testing.T) {
	ctx := context.Background()
	s, fake := newS3(t)
	key := "stores/s1/products/p1/i1/full.webp"
	path := "/photos/" + key

	if err := s.Put(ctx, key, strings.NewReader("photo"), "image/webp"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains([]byte(fake.objects[path]), []byte("photo")) {
		t.Fatalf("objects: %q", fake.objects)
	}
	h := fake.headers[path]
	if h.Get("Content-Type") != "image/webp" || h.Get("Cache-Control") != immutable {
		t.Errorf("headers: %v", h)
	}
	if got := s.URL(key); got != "https://files.example/"+key {
		t.Errorf("url %q", got)
	}
	for range 2 { // отсутствующий файл - не ошибка
		if err := s.Delete(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	if len(fake.objects) != 0 {
		t.Errorf("objects: %q", fake.objects)
	}
}

func TestS3Errors(t *testing.T) {
	ctx := context.Background()
	s, fake := newS3(t)
	if err := s.Put(ctx, "../a.webp", strings.NewReader("x"), ""); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("put: %v", err)
	}
	if err := s.Delete(ctx, "../a.webp"); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("delete: %v", err)
	}
	fake.status = http.StatusForbidden
	for name, err := range map[string]error{
		"put":    s.Put(ctx, "a.webp", strings.NewReader("x"), ""),
		"delete": s.Delete(ctx, "a.webp"),
	} {
		if err == nil || strings.Contains(err.Error(), "top-secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
