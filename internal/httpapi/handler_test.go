package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"testing"
	"time"

	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
	"github.com/madman/goshort/internal/httpapi"
	api "github.com/madman/goshort/internal/httpapi/gen"
)

type mockService struct {
	createURLFunc func(ctx context.Context, targetURL string, expiresAt *time.Time) (*domainurl.URL, error)
	getURLFunc    func(ctx context.Context, code string) (*domainurl.URL, error)
}

func (m *mockService) CreateURL(ctx context.Context, targetURL string, expiresAt *time.Time) (*domainurl.URL, error) {
	if m.createURLFunc != nil {
		return m.createURLFunc(ctx, targetURL, expiresAt)
	}
	return &domainurl.URL{
		Code:      "aZ4m81Qx",
		TargetURL: targetURL,
		Status:    domainurl.StatusActive,
		CreatedAt: time.Now().UTC(),
		ExpiresAt: expiresAt,
	}, nil
}

func (m *mockService) GetURL(ctx context.Context, code string) (*domainurl.URL, error) {
	if m.getURLFunc != nil {
		return m.getURLFunc(ctx, code)
	}
	return &domainurl.URL{
		Code:      code,
		TargetURL: "https://example.com/target",
		Status:    domainurl.StatusActive,
		CreatedAt: time.Now().UTC(),
	}, nil
}

func TestServerHandler_GetLiveness(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	resp, err := handler.GetLiveness(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Status != api.LivenessResponseStatusUP {
		t.Errorf("expected status UP, got %v", resp.Status)
	}
}

func TestServerHandler_GetReadiness(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	resp, err := handler.GetReadiness(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	okResp, ok := resp.(*api.GetReadinessOK)
	if !ok {
		t.Fatalf("expected *api.GetReadinessOK, got %T", resp)
	}

	if okResp.Status != api.ReadinessResponseStatusUP {
		t.Errorf("expected status UP, got %v", okResp.Status)
	}
}

func TestServerHandler_CreateURL_Success(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	targetURL, err := url.Parse("https://example.com/long/path")
	if err != nil {
		t.Fatalf("failed to parse test URL: %v", err)
	}

	req := &api.CreateURLRequest{
		URL: *targetURL,
	}

	resp, err := handler.CreateURL(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	urlResp, ok := resp.(*api.URLResponse)
	if !ok {
		t.Fatalf("expected *api.URLResponse, got %T", resp)
	}

	if urlResp.Code != "aZ4m81Qx" {
		t.Errorf("expected code aZ4m81Qx, got %s", urlResp.Code)
	}
	if urlResp.ShortURL != "http://localhost:8080/aZ4m81Qx" {
		t.Errorf("expected shortURL http://localhost:8080/aZ4m81Qx, got %s", urlResp.ShortURL)
	}
	if urlResp.TargetURL.String() != targetURL.String() {
		t.Errorf("expected target URL %s, got %s", targetURL, urlResp.TargetURL.String())
	}
}

func TestServerHandler_CreateURL_InvalidURL(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{
		createURLFunc: func(ctx context.Context, targetURL string, expiresAt *time.Time) (*domainurl.URL, error) {
			return nil, domainurl.ErrInvalidURL
		},
	}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	targetURL, _ := url.Parse("ftp://example.com")
	req := &api.CreateURLRequest{URL: *targetURL}

	resp, err := handler.CreateURL(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	badReq, ok := resp.(*api.CreateURLBadRequest)
	if !ok {
		t.Fatalf("expected *api.CreateURLBadRequest, got %T", resp)
	}
	if badReq.Error.Code != "INVALID_URL" {
		t.Errorf("expected code INVALID_URL, got %s", badReq.Error.Code)
	}
}

func TestServerHandler_CreateURL_DatabaseUnavailable(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{
		createURLFunc: func(ctx context.Context, targetURL string, expiresAt *time.Time) (*domainurl.URL, error) {
			return nil, domainurl.ErrDatabaseUnavailable
		},
	}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	targetURL, _ := url.Parse("https://example.com")
	req := &api.CreateURLRequest{URL: *targetURL}

	resp, err := handler.CreateURL(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	svcUnavail, ok := resp.(*api.CreateURLServiceUnavailable)
	if !ok {
		t.Fatalf("expected *api.CreateURLServiceUnavailable, got %T", resp)
	}
	if svcUnavail.Error.Code != "SERVICE_UNAVAILABLE" {
		t.Errorf("expected code SERVICE_UNAVAILABLE, got %s", svcUnavail.Error.Code)
	}
}

func TestServerHandler_RedirectURL_Success(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{
		getURLFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return &domainurl.URL{
				Code:      code,
				TargetURL: "https://example.com/dest",
				Status:    domainurl.StatusActive,
			}, nil
		},
	}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	params := api.RedirectURLParams{Code: "aZ4m81Qx"}
	resp, err := handler.RedirectURL(context.Background(), params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	foundResp, ok := resp.(*api.RedirectURLFound)
	if !ok {
		t.Fatalf("expected *api.RedirectURLFound, got %T", resp)
	}

	loc, ok := foundResp.Location.Get()
	if !ok || loc != "https://example.com/dest" {
		t.Errorf("expected location header https://example.com/dest, got %s", loc)
	}
	cc, ok := foundResp.CacheControl.Get()
	if !ok || cc != "no-store" {
		t.Errorf("expected Cache-Control no-store, got %s", cc)
	}
}

func TestServerHandler_RedirectURL_NotFound(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{
		getURLFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return nil, domainurl.ErrURLNotFound
		},
	}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	params := api.RedirectURLParams{Code: "aZ4m81Qx"}
	resp, err := handler.RedirectURL(context.Background(), params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	notFoundResp, ok := resp.(*api.RedirectURLNotFound)
	if !ok {
		t.Fatalf("expected *api.RedirectURLNotFound, got %T", resp)
	}
	if notFoundResp.Error.Code != "NOT_FOUND" {
		t.Errorf("expected error code NOT_FOUND, got %s", notFoundResp.Error.Code)
	}
}

func TestServerHandler_RedirectURL_Expired(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{
		getURLFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return nil, domainurl.ErrURLExpired
		},
	}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	params := api.RedirectURLParams{Code: "aZ4m81Qx"}
	resp, err := handler.RedirectURL(context.Background(), params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	notFoundResp, ok := resp.(*api.RedirectURLNotFound)
	if !ok {
		t.Fatalf("expected *api.RedirectURLNotFound, got %T", resp)
	}
	if notFoundResp.Error.Code != "EXPIRED" {
		t.Errorf("expected error code EXPIRED, got %s", notFoundResp.Error.Code)
	}
}

func TestServerHandler_RedirectURL_Blocked(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{
		getURLFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return nil, domainurl.ErrURLBlocked
		},
	}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	params := api.RedirectURLParams{Code: "aZ4m81Qx"}
	resp, err := handler.RedirectURL(context.Background(), params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	notFoundResp, ok := resp.(*api.RedirectURLNotFound)
	if !ok {
		t.Fatalf("expected *api.RedirectURLNotFound, got %T", resp)
	}
	if notFoundResp.Error.Code != "BLOCKED" {
		t.Errorf("expected error code BLOCKED, got %s", notFoundResp.Error.Code)
	}
}

func TestServerHandler_RedirectURL_DatabaseUnavailable(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{BaseURL: "http://localhost:8080"}
	svc := &mockService{
		getURLFunc: func(ctx context.Context, code string) (*domainurl.URL, error) {
			return nil, domainurl.ErrDatabaseUnavailable
		},
	}
	handler := httpapi.NewServerHandler(httpapi.ServerHandlerParams{Service: svc, Cfg: cfg, Logger: logger})

	params := api.RedirectURLParams{Code: "aZ4m81Qx"}
	resp, err := handler.RedirectURL(context.Background(), params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	unavailResp, ok := resp.(*api.RedirectURLServiceUnavailable)
	if !ok {
		t.Fatalf("expected *api.RedirectURLServiceUnavailable, got %T", resp)
	}
	if unavailResp.Error.Code != "SERVICE_UNAVAILABLE" {
		t.Errorf("expected error code SERVICE_UNAVAILABLE, got %s", unavailResp.Error.Code)
	}
}
