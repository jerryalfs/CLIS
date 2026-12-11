package http

// maxBodyBytes bounds an intake delivery; HubSpot batches are far smaller.
const maxBodyBytes = 1 << 20

// errorResponse is the body of every non-2xx answer.
type errorResponse struct {
	Error     string `json:"error"`
	RequestID string `json:"request_id,omitempty"`
}

// failuresRequest scripts fake vendor failures in development.
type failuresRequest struct {
	Failures []string `json:"failures"`
}

// requestIDKey carries the request id in the context, so logs below can include it.
type requestIDKey struct{}
