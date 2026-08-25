package httpapi

import (
	"net/http"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/service"
)

func (a *API) health(writer http.ResponseWriter, _ *http.Request) {
	a.writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) ready(writer http.ResponseWriter, request *http.Request) {
	if err := a.store.Ping(request.Context()); err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, map[string]string{"status": "ready"})
}

func (a *API) login(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.Login(request.Context(), input.Email, input.Password)
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, result)
}

func (a *API) logout(writer http.ResponseWriter, request *http.Request) {
	token := request.Header.Get("Authorization")[len("Bearer "):]
	if len(request.Header.Get("Authorization")) < len("Bearer ") { token = "" }
	if err := a.service.Logout(request.Context(), token); err != nil {
		a.writeError(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (a *API) reserve(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		ZoneID    string `json:"zone_id"`
		VisitDate string `json:"visit_date"`
	}
	if !a.decode(writer, request, &input) {
		return
	}
	date, err := time.Parse("2006-01-02", input.VisitDate)
	if err != nil {
		a.writeError(writer, request, domain.FieldError{Field: "visit_date", Problem: "must use YYYY-MM-DD"})
		return
	}
	reservation, err := a.service.Reserve(request.Context(), service.ReserveInput{ZoneID: input.ZoneID, VisitDate: date, IdempotencyKey: request.Header.Get("Idempotency-Key")})
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusCreated, reservation)
}

func (a *API) activate(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		ProviderRef string `json:"provider_ref"`
		AmountCents int64  `json:"amount_cents"`
	}
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.Activate(request.Context(), service.ActivateInput{ReservationID: request.PathValue("id"), ProviderRef: input.ProviderRef, AmountCents: input.AmountCents, IdempotencyKey: request.Header.Get("Idempotency-Key")})
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, result)
}

func (a *API) reschedule(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		VisitDate string `json:"visit_date"`
	}
	if !a.decode(writer, request, &input) {
		return
	}
	date, err := time.Parse("2006-01-02", input.VisitDate)
	if err != nil {
		a.writeError(writer, request, domain.FieldError{Field: "visit_date", Problem: "must use YYYY-MM-DD"})
		return
	}
	result, err := a.service.Reschedule(request.Context(), request.PathValue("id"), date)
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, result)
}

func (a *API) refund(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Reason string `json:"reason"`
	}
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.Refund(request.Context(), request.PathValue("id"), input.Reason)
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, result)
}

func (a *API) gateCheck(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		VisitorID  string    `json:"visitor_id"`
		VenueID    string    `json:"venue_id"`
		OccurredAt time.Time `json:"occurred_at"`
	}
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.CheckGate(request.Context(), service.GateCheckInput{VisitorID: input.VisitorID, VenueID: input.VenueID, OccurredAt: input.OccurredAt})
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, result)
}

func (a *API) offlineUpload(writer http.ResponseWriter, request *http.Request) {
	var input service.OfflineUploadInput
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.UploadOfflineScans(request.Context(), input)
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, result)
}

func (a *API) bookMuseum(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		SlotID string `json:"slot_id"`
	}
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.BookMuseum(request.Context(), input.SlotID)
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusCreated, result)
}

func (a *API) cancelMuseum(writer http.ResponseWriter, request *http.Request) {
	result, err := a.service.CancelMuseumBooking(request.Context(), request.PathValue("id"))
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, result)
}

func (a *API) createClosure(writer http.ResponseWriter, request *http.Request) {
	var input domain.Closure
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.CreateClosure(request.Context(), input)
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusCreated, result)
}

func (a *API) createRelease(writer http.ResponseWriter, request *http.Request) {
	var input domain.ExceptionalRelease
	if !a.decode(writer, request, &input) {
		return
	}
	result, err := a.service.CreateExceptionalRelease(request.Context(), input)
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusCreated, result)
}

func (a *API) auditEvents(writer http.ResponseWriter, request *http.Request) {
	result, err := a.service.AuditEvents(request.Context(), pageFrom(request))
	if err != nil {
		a.writeError(writer, request, err)
		return
	}
	a.writeJSON(writer, http.StatusOK, map[string]any{"items": result, "count": len(result)})
}
