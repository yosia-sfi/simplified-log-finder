package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// Log-hygiene test (U1 / DoD item 5): sensitive values never appear in the output.
func TestSensitiveValuesNeverLogged(t *testing.T) {
	const marker = "SECRET-MARKER-12345"
	var buf bytes.Buffer
	l := New(&buf, slog.LevelDebug)

	l.Info("request", "password", marker, "filter_set", marker, "sentence", marker,
		"log_line", marker, "Authorization", marker, "csrf_token", marker,
		slog.Group("req", slog.String("identifier_value", marker)))

	out := buf.String()
	if strings.Contains(out, marker) {
		t.Fatalf("sensitive value leaked into log output: %s", out)
	}
	if !strings.Contains(out, Redacted) {
		t.Fatalf("expected redaction marker in output: %s", out)
	}
}

func TestSafeKeysKept(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, slog.LevelInfo)
	l.Info("served", "status", 200, "method", "GET", "path", "/healthz")
	out := buf.String()
	for _, want := range []string{`"status":200`, `"method":"GET"`, `"path":"/healthz"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
}
