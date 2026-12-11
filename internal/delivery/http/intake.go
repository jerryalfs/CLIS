package http

import (
	"io"
	"net/http"

	"github.com/jery/cils/internal/domain"
)

// intakeDelivery receives a vendor delivery (stand-in for the HubSpot webhook and the Salesforce
// change stream). It answers 202 only after the changes are committed to the inbox; on a storage
// error it answers 503 so the vendor redelivers, which is safe because the inbox de-duplicates.
func (delivery *Handler) intakeDelivery(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxBodyBytes))
	if err != nil {
		delivery.writeError(writer, request, domain.ErrInvalid)
		return
	}
	result, err := delivery.intake.Accept(request.Context(), domain.SystemName(request.PathValue("system")), body)
	if err != nil {
		delivery.writeError(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, result)
}
