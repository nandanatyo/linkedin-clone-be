package fakes

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"sync"
	"time"
)

type Redis struct {
	mu     sync.Mutex
	values map[string]string
}

func NewRedis() *Redis { return &Redis{values: map[string]string{}} }

func (r *Redis) Set(_ context.Context, key string, value interface{}, _ time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values[key] = fmt.Sprint(value)
	return nil
}

func (r *Redis) Get(_ context.Context, key string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	value, ok := r.values[key]
	if !ok {
		return "", errors.New("key not found")
	}
	return value, nil
}

func (r *Redis) Delete(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.values, key)
	return nil
}

func (r *Redis) Exists(ctx context.Context, key string) (bool, error) {
	_, err := r.Get(ctx, key)
	return err == nil, nil
}

type Email struct{}

func (Email) SendVerificationEmail(string, string, string) error  { return nil }
func (Email) SendPasswordResetEmail(string, string, string) error { return nil }

// Storage signs URLs without contacting S3. OnDelete, if set, handles deletes.
type Storage struct {
	OnDelete func(ctx context.Context, key string) error
}

func (*Storage) UploadImage(_ context.Context, file *multipart.FileHeader, folder string) (string, error) {
	return folder + "/" + file.Filename, nil
}

func (*Storage) UploadFile(_ context.Context, file *multipart.FileHeader, folder string) (string, error) {
	return folder + "/" + file.Filename, nil
}

func (s *Storage) DeleteFile(ctx context.Context, key string) error {
	if s.OnDelete != nil {
		return s.OnDelete(ctx, key)
	}
	return nil
}

func (*Storage) GeneratePresignedURL(key string, _ time.Duration) (string, error) {
	return "https://storage.test/" + key, nil
}

func (*Storage) TestConnection() error { return nil }
