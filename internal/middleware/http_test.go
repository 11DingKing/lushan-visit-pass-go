package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/11DingKing/lushan-visit-pass-go/internal/idgen"
	"github.com/11DingKing/lushan-visit-pass-go/internal/observability"
	"github.com/11DingKing/lushan-visit-pass-go/internal/requestctx"
)

func TestRequestIDPreservesValidCallerValue(t *testing.T) {
	handler := RequestID(idgen.NewSequence(1))(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if requestctx.RequestID(request.Context()) != "caller-id" {
			t.Fatalf("context request ID = %q", requestctx.RequestID(request.Context()))
		}
		writer.WriteHeader(http.StatusAccepted)
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("X-Request-ID", "caller-id")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusAccepted || recorder.Header().Get("X-Request-ID") != "caller-id" {
		t.Fatalf("response = %d headers=%v", recorder.Code, recorder.Header())
	}
}

func TestRequestIDReplacesMissingAndOversizedValues(t *testing.T) {
	for _, value := range []string{"", strings.Repeat("x", 129)} {
		handler := RequestID(idgen.NewSequence(9))(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if requestctx.RequestID(request.Context()) != "req_00000010" {
				t.Fatalf("request ID = %q", requestctx.RequestID(request.Context()))
			}
		}))
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("X-Request-ID", value)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Header().Get("X-Request-ID") != "req_00000010" {
			t.Fatalf("response ID = %q", recorder.Header().Get("X-Request-ID"))
		}
	}
}

func TestRecoveryReturnsStableJSONWithoutLeakingPanic(t *testing.T) {
	logs := &bytes.Buffer{}
	logger := observability.New(logs, "debug")
	handler := Recover(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("sensitive internal state") }))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "sensitive") || !strings.Contains(recorder.Body.String(), "internal_error") {
		t.Fatalf("body = %s", recorder.Body.String())
	}
	if !strings.Contains(logs.String(), "panic recovered") || !strings.Contains(logs.String(), "sensitive internal state") {
		t.Fatalf("logs = %s", logs.String())
	}
}

func TestLogRecordsStatusBytesAndPath(t *testing.T) {
	logs := &bytes.Buffer{}
	handler := Log(observability.New(logs, "info"))(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte("created"))
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/resource", nil))
	for _, value := range []string{`"method":"POST"`, `"path":"/resource"`, `"status":201`, `"bytes":7`} {
		if !strings.Contains(logs.String(), value) {
			t.Fatalf("logs %q missing %q", logs.String(), value)
		}
	}
}

func TestChainOrder(t *testing.T) {
	var calls []string
	middleware := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				calls = append(calls, name+" before")
				next.ServeHTTP(writer, request)
				calls = append(calls, name+" after")
			})
		}
	}
	handler := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls = append(calls, "handler") }), middleware("one"), middleware("two"))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	want := []string{"one before", "two before", "handler", "two after", "one after"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("calls = %#v", calls)
	}
}
