package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/clock"
	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/idgen"
	"github.com/11DingKing/lushan-visit-pass-go/internal/observability"
	"github.com/11DingKing/lushan-visit-pass-go/internal/service"
	"github.com/11DingKing/lushan-visit-pass-go/internal/storage/sqlite"
)

type apiFixture struct {
	handler http.Handler
	store   *sqlite.DB
	clock   *clock.Fake
	logs    *bytes.Buffer
}

func newAPIFixture(t *testing.T) apiFixture {
	t.Helper()
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	current := clock.NewFake(time.Date(2026, 8, 25, 10, 0, 0, 0, location))
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SeedDevelopment(context.Background(), current.Now(), location); err != nil {
		t.Fatal(err)
	}
	ids := idgen.NewSequence(1000)
	svc, err := service.New(store, current, ids, location, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	api, err := New(svc, store, observability.New(logs, "debug"), 4096)
	if err != nil {
		t.Fatal(err)
	}
	return apiFixture{handler: api.Handler(ids), store: store, clock: current, logs: logs}
}

func request(t *testing.T, handler http.Handler, method, path, token string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func login(t *testing.T, fixture apiFixture, email string) string {
	t.Helper()
	response := request(t, fixture.handler, http.MethodPost, "/v1/auth/login", "", map[string]any{"email": email, "password": "change-me-now"}, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", response.Code, response.Body.String())
	}
	var result struct {
		Token string      `json:"token"`
		User  domain.User `json:"user"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Token == "" || result.User.Email != email {
		t.Fatalf("login result = %+v", result)
	}
	return result.Token
}

func errorCode(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response %q: %v", response.Body.String(), err)
	}
	if body.Error.Message == "" || body.Error.RequestID == "" {
		t.Fatalf("incomplete error response: %+v", body)
	}
	return body.Error.Code
}

func TestHealthReadinessAndRequestID(t *testing.T) {
	fixture := newAPIFixture(t)
	health := request(t, fixture.handler, http.MethodGet, "/healthz", "", nil, map[string]string{"X-Request-ID": "caller-request-id"})
	if health.Code != http.StatusOK || health.Header().Get("X-Request-ID") != "caller-request-id" {
		t.Fatalf("health = %d headers=%v body=%s", health.Code, health.Header(), health.Body.String())
	}
	ready := request(t, fixture.handler, http.MethodGet, "/readyz", "", nil, nil)
	if ready.Code != http.StatusOK || !strings.Contains(ready.Body.String(), `"ready"`) {
		t.Fatalf("ready = %d %s", ready.Code, ready.Body.String())
	}
	if ready.Header().Get("X-Request-ID") == "" {
		t.Fatal("generated request ID absent")
	}
	if !strings.Contains(fixture.logs.String(), `"path":"/healthz"`) || !strings.Contains(fixture.logs.String(), `"status":200`) {
		t.Fatalf("logs missing request metadata: %s", fixture.logs.String())
	}
}

func TestLoginReserveActivateAndLogoutHTTPFlow(t *testing.T) {
	fixture := newAPIFixture(t)
	token := login(t, fixture, "visitor@example.test")
	reserve := request(t, fixture.handler, http.MethodPost, "/v1/reservations", token, map[string]any{"zone_id": "zone_guling", "visit_date": "2026-08-26"}, map[string]string{"Idempotency-Key": "http-reserve-key-01"})
	if reserve.Code != http.StatusCreated {
		t.Fatalf("reserve = %d %s", reserve.Code, reserve.Body.String())
	}
	var reservation domain.Reservation
	if err := json.Unmarshal(reserve.Body.Bytes(), &reservation); err != nil {
		t.Fatal(err)
	}
	if reservation.ID == "" || reservation.Status != domain.ReservationHeld {
		t.Fatalf("reservation = %+v", reservation)
	}
	replay := request(t, fixture.handler, http.MethodPost, "/v1/reservations", token, map[string]any{"zone_id": "zone_guling", "visit_date": "2026-08-26"}, map[string]string{"Idempotency-Key": "http-reserve-key-01"})
	if replay.Code != http.StatusCreated {
		t.Fatalf("reserve replay = %d %s", replay.Code, replay.Body.String())
	}
	var replayed domain.Reservation
	if err := json.Unmarshal(replay.Body.Bytes(), &replayed); err != nil {
		t.Fatal(err)
	}
	if replayed.ID != reservation.ID {
		t.Fatalf("replayed ID = %s, want %s", replayed.ID, reservation.ID)
	}
	activation := request(t, fixture.handler, http.MethodPost, "/v1/reservations/"+reservation.ID+"/activate", token, map[string]any{"provider_ref": "http-provider-ref", "amount_cents": 16000}, map[string]string{"Idempotency-Key": "http-activate-key-1"})
	if activation.Code != http.StatusOK {
		t.Fatalf("activate = %d %s", activation.Code, activation.Body.String())
	}
	var activated service.Activation
	if err := json.Unmarshal(activation.Body.Bytes(), &activated); err != nil {
		t.Fatal(err)
	}
	if activated.Pass.Status != domain.PassActive || activated.Reservation.Status != domain.ReservationActive {
		t.Fatalf("activation = %+v", activated)
	}
	logout := request(t, fixture.handler, http.MethodPost, "/v1/auth/logout", token, nil, nil)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", logout.Code, logout.Body.String())
	}
	after := request(t, fixture.handler, http.MethodPost, "/v1/reservations", token, map[string]any{"zone_id": "zone_guling", "visit_date": "2026-08-27"}, map[string]string{"Idempotency-Key": "after-logout-key"})
	if after.Code != http.StatusUnauthorized || errorCode(t, after) != "unauthorized" {
		t.Fatalf("after logout = %d %s", after.Code, after.Body.String())
	}
}

func TestHTTPAuthenticationAuthorizationAndStableErrors(t *testing.T) {
	fixture := newAPIFixture(t)
	unauthenticated := request(t, fixture.handler, http.MethodPost, "/v1/reservations", "", map[string]any{"zone_id": "zone_guling", "visit_date": "2026-08-26"}, nil)
	if unauthenticated.Code != http.StatusUnauthorized || errorCode(t, unauthenticated) != "unauthorized" {
		t.Fatalf("unauthenticated = %d %s", unauthenticated.Code, unauthenticated.Body.String())
	}
	inspector := login(t, fixture, "inspector@example.test")
	forbidden := request(t, fixture.handler, http.MethodPost, "/v1/reservations", inspector, map[string]any{"zone_id": "zone_guling", "visit_date": "2026-08-26"}, map[string]string{"Idempotency-Key": "inspector-reserve"})
	if forbidden.Code != http.StatusForbidden || errorCode(t, forbidden) != "forbidden" {
		t.Fatalf("forbidden = %d %s", forbidden.Code, forbidden.Body.String())
	}
	visitor := login(t, fixture, "visitor@example.test")
	invalid := request(t, fixture.handler, http.MethodPost, "/v1/reservations", visitor, map[string]any{"zone_id": "zone_guling", "visit_date": "tomorrow"}, map[string]string{"Idempotency-Key": "invalid-date-key"})
	if invalid.Code != http.StatusBadRequest || errorCode(t, invalid) != "validation_failed" {
		t.Fatalf("invalid = %d %s", invalid.Code, invalid.Body.String())
	}
	missing := request(t, fixture.handler, http.MethodPost, "/v1/reservations", visitor, map[string]any{"zone_id": "missing", "visit_date": "2026-08-26"}, map[string]string{"Idempotency-Key": "missing-zone-key"})
	if missing.Code != http.StatusNotFound || errorCode(t, missing) != "not_found" {
		t.Fatalf("missing = %d %s", missing.Code, missing.Body.String())
	}
}

func TestHTTPRejectsUnknownFieldsTrailingJSONAndLargeBodies(t *testing.T) {
	fixture := newAPIFixture(t)
	token := login(t, fixture, "visitor@example.test")
	unknown := request(t, fixture.handler, http.MethodPost, "/v1/reservations", token, map[string]any{"zone_id": "zone_guling", "visit_date": "2026-08-26", "secret": true}, map[string]string{"Idempotency-Key": "unknown-field-key"})
	if unknown.Code != http.StatusBadRequest || errorCode(t, unknown) != "validation_failed" {
		t.Fatalf("unknown = %d %s", unknown.Code, unknown.Body.String())
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/reservations", strings.NewReader(`{"zone_id":"zone_guling","visit_date":"2026-08-26"} {}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "trailing-json-key")
	recorder := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusBadRequest || errorCode(t, recorder) != "validation_failed" {
		t.Fatalf("trailing = %d %s", recorder.Code, recorder.Body.String())
	}
	largeBody := map[string]any{"email": strings.Repeat("x", 5000), "password": "change-me-now"}
	large := request(t, fixture.handler, http.MethodPost, "/v1/auth/login", "", largeBody, nil)
	if large.Code != http.StatusBadRequest {
		t.Fatalf("large body = %d %s", large.Code, large.Body.String())
	}
}

func TestDispatcherClosureReleaseAndAuditHTTP(t *testing.T) {
	fixture := newAPIFixture(t)
	dispatcher := login(t, fixture, "dispatcher@example.test")
	closure := request(t, fixture.handler, http.MethodPost, "/v1/closures", dispatcher, map[string]any{"venue_id": "venue_flower_path", "starts_at": "2026-08-25T10:00:00+08:00", "ends_at": "2026-08-25T12:00:00+08:00", "reason": "high wind"}, nil)
	if closure.Code != http.StatusCreated {
		t.Fatalf("closure = %d %s", closure.Code, closure.Body.String())
	}
	release := request(t, fixture.handler, http.MethodPost, "/v1/exceptional-releases", dispatcher, map[string]any{"visitor_id": "usr_visitor", "venue_id": "venue_flower_path", "reason": "guided exit", "expires_at": "2026-08-25T11:00:00+08:00", "max_uses": 1}, nil)
	if release.Code != http.StatusCreated {
		t.Fatalf("release = %d %s", release.Code, release.Body.String())
	}
	auditResponse := request(t, fixture.handler, http.MethodGet, "/v1/audit-events?limit=1&offset=1", dispatcher, nil, nil)
	if auditResponse.Code != http.StatusOK {
		t.Fatalf("audit = %d %s", auditResponse.Code, auditResponse.Body.String())
	}
	var page struct {
		Items []domain.AuditEvent `json:"items"`
		Count int                 `json:"count"`
	}
	if err := json.Unmarshal(auditResponse.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Count != 1 {
		t.Fatalf("audit page = %+v", page)
	}
}

func TestGateAndOfflineHTTPContracts(t *testing.T) {
	fixture := newAPIFixture(t)
	inspector := login(t, fixture, "inspector@example.test")
	gate := request(t, fixture.handler, http.MethodPost, "/v1/gate-checks", inspector, map[string]any{"visitor_id": "usr_visitor", "venue_id": "venue_flower_path", "occurred_at": fixture.clock.Now()}, nil)
	if gate.Code != http.StatusOK {
		t.Fatalf("gate = %d %s", gate.Code, gate.Body.String())
	}
	var check domain.GateCheck
	if err := json.Unmarshal(gate.Body.Bytes(), &check); err != nil {
		t.Fatal(err)
	}
	if check.Decision != domain.GateDenied || check.ReasonCode != "pass_not_found" {
		t.Fatalf("check = %+v", check)
	}
	upload := request(t, fixture.handler, http.MethodPost, "/v1/offline-scans/upload", inspector, map[string]any{"device_id": "device-1", "batch_key": "batch-1", "items": []map[string]any{{"event_id": "event-1", "visitor_id": "usr_visitor", "venue_id": "venue_flower_path", "occurred_at": fixture.clock.Now()}}}, nil)
	if upload.Code != http.StatusOK {
		t.Fatalf("upload = %d %s", upload.Code, upload.Body.String())
	}
	var result service.OfflineUploadResult
	if err := json.Unmarshal(upload.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Rejected != 1 || len(result.Items) != 1 {
		t.Fatalf("upload result = %+v", result)
	}
}

func TestNewRejectsInvalidDependencies(t *testing.T) {
	logger := observability.New(io.Discard, "info")
	if _, err := New(nil, nil, logger, 1024); err == nil {
		t.Fatal("nil dependencies accepted")
	}
	fixture := newAPIFixture(t)
	location, _ := time.LoadLocation("Asia/Shanghai")
	svc, err := service.New(fixture.store, fixture.clock, idgen.NewSequence(1), location, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(svc, fixture.store, logger, 0); err == nil {
		t.Fatal("zero body limit accepted")
	}
}
