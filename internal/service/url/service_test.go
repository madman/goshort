package urlservice_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	domainurl "github.com/madman/goshort/internal/domain/url"
	urlservice "github.com/madman/goshort/internal/service/url"
)

type mockRepo struct {
	saveFunc      func(ctx context.Context, u *domainurl.URL) error
	getByCodeFunc func(ctx context.Context, code string) (*domainurl.URL, error)
}

func (m *mockRepo) Save(ctx context.Context, u *domainurl.URL) error {
	if m.saveFunc != nil {
		return m.saveFunc(ctx, u)
	}
	return nil
}

func (m *mockRepo) GetByCode(ctx context.Context, code string) (*domainurl.URL, error) {
	if m.getByCodeFunc != nil {
		return m.getByCodeFunc(ctx, code)
	}
	return nil, domainurl.ErrURLNotFound
}

func TestURLService_CreateURL_Success(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	saved := false

	repo := &mockRepo{
		saveFunc: func(ctx context.Context, u *domainurl.URL) error {
			saved = true
			if u.TargetURL != "https://example.com/test" {
				t.Errorf("unexpected target URL: %s", u.TargetURL)
			}
			return nil
		},
	}

	svc := urlservice.NewService(repo, logger)
	res, err := svc.CreateURL(context.Background(), "https://example.com/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !saved {
		t.Errorf("expected repo.Save to be called")
	}

	if len(res.Code) != 8 {
		t.Errorf("expected code length 8, got %d", len(res.Code))
	}
}

func TestURLService_CreateURL_InvalidScheme(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &mockRepo{}
	svc := urlservice.NewService(repo, logger)

	invalidURLs := []string{
		"ftp://example.com",
		"javascript:alert(1)",
		"invalid-url",
		"",
	}

	for _, invalidURL := range invalidURLs {
		_, err := svc.CreateURL(context.Background(), invalidURL, nil)
		if err == nil {
			t.Errorf("expected error for invalid URL %q, got nil", invalidURL)
		}
		if !errors.Is(err, domainurl.ErrInvalidURL) {
			t.Errorf("expected ErrInvalidURL, got %v", err)
		}
	}
}

func TestURLService_CreateURL_CollisionRetrySuccess(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	attempts := 0

	repo := &mockRepo{
		saveFunc: func(ctx context.Context, u *domainurl.URL) error {
			attempts++
			if attempts < 3 {
				return domainurl.ErrCodeCollision
			}
			return nil
		},
	}

	svc := urlservice.NewService(repo, logger)
	res, err := svc.CreateURL(context.Background(), "https://example.com/retry", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if attempts != 3 {
		t.Errorf("expected 3 save attempts, got %d", attempts)
	}
	if res == nil {
		t.Errorf("expected non-nil response")
	}
}

func TestURLService_CreateURL_MaxCollisionsExceeded(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	repo := &mockRepo{
		saveFunc: func(ctx context.Context, u *domainurl.URL) error {
			return domainurl.ErrCodeCollision
		},
	}

	svc := urlservice.NewService(repo, logger)
	_, err := svc.CreateURL(context.Background(), "https://example.com/always-collide", nil)
	if err == nil {
		t.Fatalf("expected error when max retries exceeded, got nil")
	}

	if !errors.Is(err, domainurl.ErrCodeCollision) {
		t.Errorf("expected ErrCodeCollision, got %v", err)
	}
}

func TestURLService_GetURL_Success(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/target",
				Status:    domainurl.StatusActive,
				CreatedAt: time.Now().UTC(),
			}, nil
		},
	}

	svc := urlservice.NewService(repo, logger)
	u, err := svc.GetURL(context.Background(), "aZ4m81Qx")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.TargetURL != "https://example.com/target" {
		t.Errorf("expected target URL https://example.com/target, got %s", u.TargetURL)
	}
}

func TestURLService_GetURL_NotFound(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return nil, domainurl.ErrURLNotFound
		},
	}

	svc := urlservice.NewService(repo, logger)
	_, err := svc.GetURL(context.Background(), "notexist")
	if !errors.Is(err, domainurl.ErrURLNotFound) {
		t.Errorf("expected ErrURLNotFound, got %v", err)
	}
}

func TestURLService_GetURL_Expired(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	past := time.Now().UTC().Add(-10 * time.Minute)

	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/expired",
				Status:    domainurl.StatusActive,
				ExpiresAt: &past,
			}, nil
		},
	}

	svc := urlservice.NewService(repo, logger)
	_, err := svc.GetURL(context.Background(), "expired1")
	if !errors.Is(err, domainurl.ErrURLExpired) {
		t.Errorf("expected ErrURLExpired, got %v", err)
	}
}

func TestURLService_GetURL_Blocked(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/blocked",
				Status:    domainurl.StatusBlocked,
			}, nil
		},
	}

	svc := urlservice.NewService(repo, logger)
	_, err := svc.GetURL(context.Background(), "blocked1")
	if !errors.Is(err, domainurl.ErrURLBlocked) {
		t.Errorf("expected ErrURLBlocked, got %v", err)
	}
}

func TestURLService_GetURL_DatabaseUnavailable(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &mockRepo{
		getByCodeFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return nil, domainurl.ErrDatabaseUnavailable
		},
	}

	svc := urlservice.NewService(repo, logger)
	_, err := svc.GetURL(context.Background(), "dbdown11")
	if !errors.Is(err, domainurl.ErrDatabaseUnavailable) {
		t.Errorf("expected ErrDatabaseUnavailable, got %v", err)
	}
}
