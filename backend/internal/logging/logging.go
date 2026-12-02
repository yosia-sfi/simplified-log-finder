// Package logging builds the finder's structured JSON logger.
// It never writes filter values, sentences, log content, passwords or tokens (Req 30, design "Observability of the Finder").
package logging

import (
	"io"
	"log/slog"
	"strings"
)

// Redacted is written in place of a sensitive value.
const Redacted = "[redacted]"

// sensitiveKeys are attribute keys whose values must never reach the log.
var sensitiveKeys = []string{
	"password", "token", "secret", "cookie", "authorization", "csrf",
	"filter", "sentence", "query", "line", "log_content", "body", "identifier", "value",
}

func isSensitive(key string) bool {
	k := strings.ToLower(key)
	for _, s := range sensitiveKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// New returns a JSON logger that redacts sensitive attribute keys, including keys inside groups.
func New(w io.Writer, level slog.Level) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Value.Kind() == slog.KindGroup {
				return a
			}
			if isSensitive(a.Key) {
				return slog.String(a.Key, Redacted)
			}
			return a
		},
	})
	return slog.New(h)
}
