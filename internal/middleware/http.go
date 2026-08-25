package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/idgen"
	"github.com/11DingKing/lushan-visit-pass-go/internal/requestctx"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusRecorder) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	count, err := w.ResponseWriter.Write(body)
	w.bytes += count
	return count, err
}

func RequestID(ids idgen.Generator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			requestID := strings.TrimSpace(request.Header.Get("X-Request-ID"))
			if requestID == "" || len(requestID) > 128 {
				generated, err := ids.New("req")
				if err != nil {
					http.Error(writer, "request identifier unavailable", http.StatusServiceUnavailable)
					return
				}
				requestID = generated
			}
			writer.Header().Set("X-Request-ID", requestID)
			next.ServeHTTP(writer, request.WithContext(requestctx.WithRequestID(request.Context(), requestID)))
		})
	}
}

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.ErrorContext(request.Context(), "panic recovered", "panic", fmt.Sprint(recovered), "stack", string(debug.Stack()), "request_id", requestctx.RequestID(request.Context()))
					writer.Header().Set("Content-Type", "application/json")
					writer.WriteHeader(http.StatusInternalServerError)
					_, _ = writer.Write([]byte(`{"error":{"code":"internal_error","message":"internal server error"}}`))
				}
			}()
			next.ServeHTTP(writer, request)
		})
	}
}

func Log(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			started := time.Now()
			recorder := &statusRecorder{ResponseWriter: writer}
			next.ServeHTTP(recorder, request)
			status := recorder.status
			if status == 0 {
				status = http.StatusOK
			}
			logger.InfoContext(request.Context(), "http request", "method", request.Method, "path", request.URL.Path,
				"status", status, "bytes", recorder.bytes, "duration_ms", time.Since(started).Milliseconds(), "request_id", requestctx.RequestID(request.Context()))
		})
	}
}

func Chain(handler http.Handler, middleware ...func(http.Handler) http.Handler) http.Handler {
	for index := len(middleware) - 1; index >= 0; index-- {
		handler = middleware[index](handler)
	}
	return handler
}
