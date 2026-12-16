package files

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// s3Timeout ограничивает одну операцию вместе с повторами.
const s3Timeout = 10 * time.Second

// immutable: файл по своему адресу не меняется, новая фотография - новый ID.
const immutable = "public, max-age=31536000, immutable"

// S3Settings - доступ к бакету S3-compatible хранилища.
type S3Settings struct {
	Endpoint  string // https://host без пути
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
}

// S3 хранит файлы в бакете. Браузер берёт их оттуда напрямую, API их не отдаёт.
type S3 struct {
	client    *minio.Client
	bucket    string
	publicURL string
}

// NewS3 создаёт драйвер. Соединение открывается при первой операции: сбой
// хранилища не должен мешать API запуститься.
func NewS3(settings S3Settings, publicURL string) (*S3, error) {
	endpoint, err := url.Parse(settings.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("files: s3 endpoint: %w", err)
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(settings.AccessKey, settings.SecretKey, ""),
		Secure:       endpoint.Scheme == "https",
		Region:       settings.Region,
		BucketLookup: minio.BucketLookupPath,
		MaxRetries:   3,
	})
	if err != nil {
		return nil, fmt.Errorf("files: s3 client: %w", err)
	}
	return &S3{client: client, bucket: settings.Bucket, publicURL: publicURL}, nil
}

// Put записывает файл одним запросом: он появляется сразу целиком.
func (s *S3) Put(ctx context.Context, key string, data io.Reader, contentType string) error {
	if !ValidKey(key) {
		return ErrInvalidKey
	}
	// Размер нужен заранее. Обработанные фотографии малы и уже лежат в памяти.
	body, err := io.ReadAll(data)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s3Timeout)
	defer cancel()
	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(body), int64(len(body)), minio.PutObjectOptions{
		ContentType:      contentType,
		CacheControl:     immutable,
		SendContentMd5:   true, // хранилище отклонит повреждённый по дороге файл
		DisableMultipart: true,
	})
	if err != nil {
		return fmt.Errorf("put object: %w", err)
	}
	return nil
}

// Delete удаляет файл.
func (s *S3) Delete(ctx context.Context, key string) error {
	if !ValidKey(key) {
		return ErrInvalidKey
	}
	ctx, cancel := context.WithTimeout(ctx, s3Timeout)
	defer cancel()
	err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	if err != nil && minio.ToErrorResponse(err).Code != minio.NoSuchKey {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

// URL - publicURL и ключ.
func (s *S3) URL(key string) string { return publicFileURL(s.publicURL, key) }

func publicFileURL(base, key string) string { return strings.TrimSuffix(base, "/") + "/" + key }
