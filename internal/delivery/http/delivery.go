// Package http is the HTTP delivery: the canonical read API, operator endpoints (history,
// explain, health), vendor intake, and development-only console endpoints.
//
// delivery.go holds the shared router, the middleware and the route registration; each
// resource has its own file (organization.go, record.go, intake.go, dev.go). Handlers only
// parse requests and format responses: no business rule lives here.
package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// Handler routes requests to usecases through the domain contracts.
type Handler struct {
	intake         domain.IntakeUsecase
	query          domain.QueryUsecase
	devConsole     DevConsole
	requestTimeout time.Duration
	logger         *slog.Logger
	mux            *http.ServeMux
}

// New registers every route. devConsole may be nil (non-development environments).
// requestTimeout comes from config (http.request_timeout).
func New(intake domain.IntakeUsecase, query domain.QueryUsecase, devConsole DevConsole, requestTimeout time.Duration, logger *slog.Logger) *Handler {
	delivery := &Handler{intake: intake, query: query, devConsole: devConsole, requestTimeout: requestTimeout, logger: logger, mux: http.NewServeMux()}
	delivery.mux.HandleFunc("GET /v1/health/sync", delivery.health)
	delivery.mux.HandleFunc("GET /v1/organizations/{id}", delivery.getOrganization)
	delivery.mux.HandleFunc("GET /v1/records/{id}/history", delivery.history)
	delivery.mux.HandleFunc("GET /v1/records/{id}/explain", delivery.explain)
	delivery.mux.HandleFunc("POST /v1/intake/{system}", delivery.intakeDelivery)
	if devConsole != nil {
		delivery.mux.HandleFunc("GET /v1/dev/hubspot/companies", delivery.devCompanies)
		delivery.mux.HandleFunc("POST /v1/dev/hubspot/failures", delivery.devScriptFailures)
	}
	return delivery
}

// ServeHTTP applies the request middleware, then routes.
func (delivery *Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	delivery.withRequestContext(delivery.mux).ServeHTTP(writer, request)
}

// withRequestContext is where the context that travels down to usecases and repositories is
// born: it carries the request deadline (http.request_timeout) and a request id, and one log
// line is written per request.
func (delivery *Handler) withRequestContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		requestID := request.Header.Get("X-Request-Id")
		if requestID == "" {
			requestID = canonical.NewID("req")
		}
		ctx, cancel := context.WithTimeout(request.Context(), delivery.requestTimeout)
		defer cancel()
		ctx = context.WithValue(ctx, requestIDKey{}, requestID)
		writer.Header().Set("X-Request-Id", requestID)
		recorder := &statusRecorder{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(recorder, request.WithContext(ctx))
		delivery.logger.InfoContext(ctx, "http request", "method", request.Method, "path", request.URL.Path,
			"status", recorder.status, "duration_ms", time.Since(started).Milliseconds(), "request_id", requestID)
	})
}
