package http

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/jery/cils/internal/domain"
)

// DevConsole is what the development endpoints need from the fake vendor: inspect its records,
// script failures. Development tooling, not a usecase, so it is declared here with its only
// consumer instead of in domain/usecase.go. Registered only when env is "development".
type DevConsole interface {
	Snapshot() any
	ScriptFailures(kinds []string) error
}

// devCompanies shows the fake HubSpot's companies (development only).
func (delivery *Handler) devCompanies(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, delivery.devConsole.Snapshot())
}

// devScriptFailures queues fake vendor failures, e.g. {"failures":["rate_limited","rate_limited"]}.
func (delivery *Handler) devScriptFailures(writer http.ResponseWriter, request *http.Request) {
	var body failuresRequest
	if err := json.NewDecoder(io.LimitReader(request.Body, maxBodyBytes)).Decode(&body); err != nil {
		delivery.writeError(writer, request, domain.ErrInvalid)
		return
	}
	if err := delivery.devConsole.ScriptFailures(body.Failures); err != nil {
		writeJSON(writer, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(writer, http.StatusAccepted, body)
}
