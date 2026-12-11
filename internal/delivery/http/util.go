package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// writeError maps canonical error classes to HTTP status codes. A failure on intake becomes 503
// so vendors redeliver; a deadline becomes 504.
func (delivery *Handler) writeError(writer http.ResponseWriter, request *http.Request, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrInvalid), errors.Is(err, canonical.ErrUnknownEnum):
		status = http.StatusBadRequest
	case errors.Is(err, context.DeadlineExceeded):
		status = http.StatusGatewayTimeout
	case request.PathValue("system") != "":
		status = http.StatusServiceUnavailable
	}
	requestID, _ := request.Context().Value(requestIDKey{}).(string)
	if status >= 500 {
		delivery.logger.ErrorContext(request.Context(), "request failed", "error", err, "request_id", requestID)
	}
	writeJSON(writer, status, errorResponse{Error: err.Error(), RequestID: requestID})
}

// writeJSON writes one JSON response.
func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}

// statusRecorder captures the status code for the request log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader records the status, then forwards it.
func (recorder *statusRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}
