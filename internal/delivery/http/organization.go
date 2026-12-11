package http

import (
	"net/http"

	"github.com/jery/cils/internal/domain/canonical"
)

// health reports queue counts: the first thing an operator checks.
func (delivery *Handler) health(writer http.ResponseWriter, request *http.Request) {
	counts, err := delivery.query.Health(request.Context())
	if err != nil {
		delivery.writeError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"schema_version": canonical.SchemaVersion, "queues": counts})
}

// getOrganization returns one canonical organization: business words only, no vendor ids.
func (delivery *Handler) getOrganization(writer http.ResponseWriter, request *http.Request) {
	organization, err := delivery.query.GetOrganization(request.Context(), request.PathValue("id"))
	if err != nil {
		delivery.writeError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"schema_version": canonical.SchemaVersion, "organization": organization})
}
