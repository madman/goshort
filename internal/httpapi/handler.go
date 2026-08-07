package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/madman/goshort/internal/config"
	domainurl "github.com/madman/goshort/internal/domain/url"
	api "github.com/madman/goshort/internal/httpapi/gen"
	urlservice "github.com/madman/goshort/internal/service/url"
)

// ServerHandler implements the ogen-generated api.Handler interface for HTTP endpoints.
type ServerHandler struct {
	service urlservice.Service
	cfg     *config.Config
	logger  *slog.Logger
}

// NewServerHandler creates a new instance of ServerHandler.
func NewServerHandler(service urlservice.Service, cfg *config.Config, logger *slog.Logger) api.Handler {
	return &ServerHandler{
		service: service,
		cfg:     cfg,
		logger:  logger,
	}
}

// GetLiveness handles GET /livez requests.
func (h *ServerHandler) GetLiveness(ctx context.Context) (*api.LivenessResponse, error) {
	h.logger.DebugContext(ctx, "liveness probe checked")
	return &api.LivenessResponse{
		Status: api.LivenessResponseStatusUP,
	}, nil
}

// GetReadiness handles GET /readyz requests.
func (h *ServerHandler) GetReadiness(ctx context.Context) (api.GetReadinessRes, error) {
	h.logger.DebugContext(ctx, "readiness probe checked")
	res := &api.GetReadinessOK{
		Status:     api.ReadinessResponseStatusUP,
		Components: api.ReadinessResponseComponents{},
	}
	return res, nil
}

// CreateURL handles POST /api/v1/urls requests.
func (h *ServerHandler) CreateURL(ctx context.Context, req *api.CreateURLRequest) (api.CreateURLRes, error) {
	h.logger.DebugContext(ctx, "create URL requested", slog.String("url", req.URL.String()))

	var expiresAt *time.Time
	if req.ExpiresAt.Set && !req.ExpiresAt.Value.IsZero() {
		exp := req.ExpiresAt.Value
		expiresAt = &exp
	}

	targetURL := req.URL.String()
	createdURL, err := h.service.CreateURL(ctx, targetURL, expiresAt)
	if err != nil {
		if errors.Is(err, domainurl.ErrInvalidURL) {
			return &api.CreateURLBadRequest{
				Error: api.ErrorPayload{
					Code:    "INVALID_URL",
					Message: err.Error(),
				},
			}, nil
		}

		if errors.Is(err, domainurl.ErrDatabaseUnavailable) {
			return &api.CreateURLServiceUnavailable{
				Error: api.ErrorPayload{
					Code:    "SERVICE_UNAVAILABLE",
					Message: "database service unavailable",
				},
			}, nil
		}

		if errors.Is(err, domainurl.ErrCodeCollision) {
			return &api.CreateURLServiceUnavailable{
				Error: api.ErrorPayload{
					Code:    "COLLISION_RETRY_FAILED",
					Message: "failed to generate unique short code",
				},
			}, nil
		}

		h.logger.ErrorContext(ctx, "unexpected error in CreateURL", slog.Any("error", err))
		return &api.CreateURLServiceUnavailable{
			Error: api.ErrorPayload{
				Code:    "INTERNAL_ERROR",
				Message: "an internal error occurred",
			},
		}, nil
	}

	shortURL := fmt.Sprintf("%s/%s", strings.TrimRight(h.cfg.BaseURL, "/"), createdURL.Code)

	var optExpiresAt api.OptNilDateTime
	if createdURL.ExpiresAt != nil {
		optExpiresAt = api.NewOptNilDateTime(*createdURL.ExpiresAt)
	}

	return &api.URLResponse{
		Code:      createdURL.Code,
		ShortURL:  shortURL,
		TargetURL: req.URL,
		CreatedAt: createdURL.CreatedAt,
		ExpiresAt: optExpiresAt,
	}, nil
}

// RedirectURL handles GET /{code} requests.
func (h *ServerHandler) RedirectURL(ctx context.Context, params api.RedirectURLParams) (api.RedirectURLRes, error) {
	h.logger.DebugContext(ctx, "redirect URL requested", slog.String("code", params.Code))

	u, err := h.service.GetURL(ctx, params.Code)
	if err != nil {
		if errors.Is(err, domainurl.ErrURLNotFound) {
			return &api.RedirectURLNotFound{
				Error: api.ErrorPayload{
					Code:    "NOT_FOUND",
					Message: "short URL not found",
				},
			}, nil
		}

		if errors.Is(err, domainurl.ErrURLExpired) {
			return &api.RedirectURLNotFound{
				Error: api.ErrorPayload{
					Code:    "EXPIRED",
					Message: "short URL has expired",
				},
			}, nil
		}

		if errors.Is(err, domainurl.ErrURLBlocked) {
			return &api.RedirectURLNotFound{
				Error: api.ErrorPayload{
					Code:    "BLOCKED",
					Message: "short URL is disabled or blocked",
				},
			}, nil
		}

		if errors.Is(err, domainurl.ErrDatabaseUnavailable) {
			return &api.RedirectURLServiceUnavailable{
				Error: api.ErrorPayload{
					Code:    "SERVICE_UNAVAILABLE",
					Message: "database service unavailable",
				},
			}, nil
		}

		h.logger.ErrorContext(ctx, "unexpected error in RedirectURL", slog.String("code", params.Code), slog.Any("error", err))
		return &api.RedirectURLServiceUnavailable{
			Error: api.ErrorPayload{
				Code:    "INTERNAL_ERROR",
				Message: "an internal error occurred",
			},
		}, nil
	}

	return &api.RedirectURLFound{
		Location:     api.NewOptString(u.TargetURL),
		CacheControl: api.NewOptString("no-store"),
	}, nil
}
