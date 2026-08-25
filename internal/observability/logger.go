package observability

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

func New(output io.Writer, level string) *slog.Logger {
	if output == nil {
		output = os.Stdout
	}
	selected := slog.LevelInfo
	switch strings.ToLower(level) {
	case "debug":
		selected = slog.LevelDebug
	case "warn":
		selected = slog.LevelWarn
	case "error":
		selected = slog.LevelError
	}
	handler := slog.NewJSONHandler(output, &slog.HandlerOptions{Level: selected})
	return slog.New(handler).With("service", "lushan-visit-pass")
}
