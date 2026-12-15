// Package files хранит файлы магазинов (ADR-008). Код работает с интерфейсом
// Storage: в разработке файлы лежат на диске, в production - в S3-compatible
// хранилище (TODO(stage-10): драйвер S3).
package files

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
)

// Storage - хранилище файлов. Ключ строит только сервер из ID в базе, клиент
// путь не присылает.
type Storage interface {
	// Put записывает файл целиком: читатель не увидит половину файла.
	// contentType нужен хранилищу, которое само отдаёт файлы браузеру.
	Put(ctx context.Context, key string, data io.Reader, contentType string) error
	// Delete удаляет файл. Отсутствующий файл - не ошибка.
	Delete(ctx context.Context, key string) error
	// URL - адрес, по которому браузер получит файл.
	URL(key string) string
}

// ErrInvalidKey - ключ не из разрешённых символов или выходит за каталог.
var ErrInvalidKey = errors.New("files: invalid key")

// ErrNotFound - файла нет.
var ErrNotFound = errors.New("files: not found")

// Части ключа: строчные буквы, цифры, дефис; у последней - расширение.
var keyPattern = regexp.MustCompile(`^([a-z0-9-]+/)*[a-z0-9-]+\.[a-z0-9]+$`)

// ValidKey проверяет ключ. Точки встречаются только перед расширением, поэтому
// "..", пустые части и абсолютные пути не проходят.
func ValidKey(key string) bool {
	return len(key) <= 300 && keyPattern.MatchString(key)
}

// Local хранит файлы в каталоге на диске. os.Root не даёт выйти за каталог и
// через символьные ссылки.
type Local struct {
	root      *os.Root
	publicURL string
}

// NewLocal открывает каталог dir, создавая его при необходимости. publicURL -
// начало адреса файлов для браузера, например "/files/".
func NewLocal(dir, publicURL string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create files dir: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open files dir: %w", err)
	}
	return &Local{root: root, publicURL: publicURL}, nil
}

// Close закрывает каталог.
func (l *Local) Close() error { return l.root.Close() }

// Put пишет во временный файл рядом и переименовывает его. Тип при отдаче
// определяется по расширению, contentType не сохраняется.
func (l *Local) Put(ctx context.Context, key string, data io.Reader, _ string) error {
	if !ValidKey(key) {
		return ErrInvalidKey
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := l.root.MkdirAll(path.Dir(key), 0o750); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}
	suffix := make([]byte, 8)
	rand.Read(suffix) // не возвращает ошибку: при сбое программа завершается
	tmp := key + ".tmp-" + hex.EncodeToString(suffix)
	f, err := l.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	_, err = io.Copy(f, data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = l.root.Rename(tmp, key)
	}
	if err != nil {
		_ = l.root.Remove(tmp)
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}

// Delete удаляет файл и пустые каталоги над ним.
func (l *Local) Delete(_ context.Context, key string) error {
	if !ValidKey(key) {
		return ErrInvalidKey
	}
	if err := l.root.Remove(key); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete file: %w", err)
	}
	// Remove не удаляет непустой каталог: остальные файлы останутся.
	for dir := path.Dir(key); dir != "."; dir = path.Dir(dir) {
		if l.root.Remove(dir) != nil {
			break
		}
	}
	return nil
}

// URL - publicURL и ключ.
func (l *Local) URL(key string) string {
	return strings.TrimSuffix(l.publicURL, "/") + "/" + key
}

// Open открывает файл для отдачи. Нужен только локальному драйверу: в
// production браузер берёт файлы из хранилища напрямую.
func (l *Local) Open(key string) (*os.File, error) {
	if !ValidKey(key) {
		return nil, ErrNotFound
	}
	f, err := l.root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, ErrNotFound
	}
	return f, nil
}
