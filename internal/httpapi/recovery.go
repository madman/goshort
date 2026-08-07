package httpapi

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
)

// ErrorDetail represents structured error information inside ErrorResponse.
type ErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

// ErrorResponse represents the standard JSON error payload structure.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// Recovery returns a net/http middleware that catches panics in HTTP handlers,
// logs structured panic details using log/slog, and responds with HTTP 500 Internal Server Error.
func Recovery(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if p := recover(); p != nil {
					var panicErr error
					if err, ok := p.(error); ok {
						panicErr = err
					} else {
						panicErr = fmt.Errorf("%v", p)
					}

					stackTrace := string(debug.Stack())

					logger.ErrorContext(r.Context(), "http handler panic recovered",
						slog.Any("error", panicErr),
						slog.String("stack", stackTrace),
						slog.String("path", r.URL.Path),
						slog.String("method", r.Method),
					)

					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusInternalServerError)

					errResp := ErrorResponse{
						Error: ErrorDetail{
							Code:    "INTERNAL_SERVER_ERROR",
							Message: "Internal server error",
						},
					}

					if err := json.NewEncoder(w).Encode(errResp); err != nil {
						logger.ErrorContext(r.Context(), "failed to write panic response", slog.Any("error", err))
					}
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
