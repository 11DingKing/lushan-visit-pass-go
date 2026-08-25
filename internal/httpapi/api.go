package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/middleware"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
	"github.com/11DingKing/lushan-visit-pass-go/internal/requestctx"
	"github.com/11DingKing/lushan-visit-pass-go/internal/service"
)

type API struct {
	service   *service.Service
	store     repository.Store
	logger    *slog.Logger
	bodyLimit int64
}

func New(svc *service.Service, store repository.Store, logger *slog.Logger, bodyLimit int64) (*API, error) {
	if svc == nil || store == nil || logger == nil {
		return nil, errors.New("HTTP API dependencies are required")
	}
	if bodyLimit <= 0 {
		return nil, errors.New("HTTP body limit must be positive")
	}
	return &API{service: svc, store: store, logger: logger, bodyLimit: bodyLimit}, nil
}

func (a *API) Handler(ids interface{ New(string) (string, error) }) http.Handler {
	public := http.NewServeMux()
	public.HandleFunc("GET /healthz", a.health)
	public.HandleFunc("GET /readyz", a.ready)
	public.HandleFunc("POST /v1/auth/login", a.login)

	protected := http.NewServeMux()
	protected.HandleFunc("POST /v1/auth/logout", a.logout)
	protected.HandleFunc("POST /v1/reservations", a.reserve)
	protected.HandleFunc("POST /v1/reservations/{id}/activate", a.activate)
	protected.HandleFunc("POST /v1/reservations/{id}/reschedule", a.reschedule)
	protected.HandleFunc("POST /v1/reservations/{id}/refund", a.refund)
	protected.HandleFunc("POST /v1/gate-checks", a.gateCheck)
	protected.HandleFunc("POST /v1/offline-scans/upload", a.offlineUpload)
	protected.HandleFunc("POST /v1/museum-bookings", a.bookMuseum)
	protected.HandleFunc("POST /v1/museum-bookings/{id}/cancel", a.cancelMuseum)
	protected.HandleFunc("POST /v1/closures", a.createClosure)
	protected.HandleFunc("POST /v1/exceptional-releases", a.createRelease)
	protected.HandleFunc("GET /v1/audit-events", a.auditEvents)
	public.Handle("/v1/", a.authenticate(protected))
	return middleware.Chain(public, middleware.RequestID(ids), middleware.Recover(a.logger), middleware.Log(a.logger))
}

func (a *API) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		header := request.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			a.writeError(writer, request, domain.ErrUnauthorized)
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		user, err := a.service.Authenticate(request.Context(), token)
		if err != nil {
			a.writeError(writer, request, err)
			return
		}
		ctx := requestctx.WithActor(request.Context(), user)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func (a *API) decode(writer http.ResponseWriter, request *http.Request, target any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, a.bodyLimit)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		a.writeError(writer, request, domain.FieldError{Field: "body", Problem: err.Error()})
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		a.writeError(writer, request, domain.FieldError{Field: "body", Problem: "must contain one JSON object"})
		return false
	}
	return true
}

func (a *API) writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		a.logger.Error("write JSON response", "error", err)
	}
}

func (a *API) writeError(writer http.ResponseWriter, request *http.Request, err error) {
	status, code, message := http.StatusInternalServerError, "internal_error", "internal server error"
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		status, code, message = http.StatusUnauthorized, "unauthorized", "authentication required"
	case errors.Is(err, domain.ErrForbidden):
		status, code, message = http.StatusForbidden, "forbidden", "operation forbidden"
	case errors.Is(err, domain.ErrNotFound):
		status, code, message = http.StatusNotFound, "not_found", "resource not found"
	case errors.Is(err, domain.ErrValidation):
		status, code, message = http.StatusBadRequest, "validation_failed", err.Error()
	case errors.Is(err, domain.ErrCapacityExhausted):
		status, code, message = http.StatusConflict, "capacity_exhausted", "capacity is exhausted"
	case errors.Is(err, domain.ErrIdempotencyReuse):
		status, code, message = http.StatusConflict, "idempotency_reuse", err.Error()
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrVersionConflict), errors.Is(err, domain.ErrInvalidTransition):
		status, code, message = http.StatusConflict, "conflict", err.Error()
	case errors.Is(err, domain.ErrExpired):
		status, code, message = http.StatusGone, "expired", err.Error()
	case errors.Is(err, domain.ErrClosed):
		status, code, message = http.StatusLocked, "closed", err.Error()
	default:
		a.logger.ErrorContext(request.Context(), "request failed", "error", err, "request_id", requestctx.RequestID(request.Context()))
	}
	a.writeJSON(writer, status, map[string]any{"error": map[string]string{"code": code, "message": message, "request_id": requestctx.RequestID(request.Context())}})
}

func pageFrom(request *http.Request) domain.Page {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(request.URL.Query().Get("offset"))
	return domain.Page{Limit: limit, Offset: offset}.Normalize()
}
