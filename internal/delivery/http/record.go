package http

import (
	"net/http"

	"github.com/jery/cils/internal/domain"
	"github.com/jery/cils/internal/domain/canonical"
)

// history returns a record's story: every decision, rule and write, oldest first. Operator
// endpoint: entries may mention vendor record ids, which consumer endpoints never do.
func (delivery *Handler) history(writer http.ResponseWriter, request *http.Request) {
	story, err := delivery.query.History(request.Context(), request.PathValue("id"))
	if err != nil {
		delivery.writeError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"schema_version": canonical.SchemaVersion, "id": request.PathValue("id"), "history": story})
}

// explain answers "why is this field different in that system?". Defaults: lifecycle_stage in
// HubSpot.
func (delivery *Handler) explain(writer http.ResponseWriter, request *http.Request) {
	field, system := request.URL.Query().Get("field"), request.URL.Query().Get("system")
	if field == "" {
		field = domain.FieldLifecycleStage
	}
	if system == "" {
		system = string(domain.SystemHubSpot)
	}
	explanation, err := delivery.query.Explain(request.Context(), request.PathValue("id"), field, domain.SystemName(system))
	if err != nil {
		delivery.writeError(writer, request, err)
		return
	}
	// Embedding keeps the explanation's fields at the top level and adds the schema version.
	writeJSON(writer, http.StatusOK, struct {
		SchemaVersion string `json:"schema_version"`
		domain.Explanation
	}{canonical.SchemaVersion, explanation})
}
