package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/logging"
)

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func do(s *Server, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.Echo.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	s := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), nil)
	rec := do(s, http.MethodGet, "/healthz")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestReadyzReflectsDatabase(t *testing.T) {
	ok := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), pinger{})
	if rec := do(ok, http.MethodGet, "/readyz"); rec.Code != 200 {
		t.Fatalf("ready: %d", rec.Code)
	}
	bad := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), pinger{err: errors.New("down")})
	rec := do(bad, http.MethodGet, "/readyz")
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), `"not_ready"`) {
		t.Fatalf("not ready: %d %s", rec.Code, rec.Body)
	}
}

func TestUnknownPathUsesErrorEnvelope(t *testing.T) {
	s := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), nil)
	rec := do(s, http.MethodGet, "/nope")
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"error":{"code":"not_found"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestMetricsCountsRequests(t *testing.T) {
	s := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), nil)
	do(s, http.MethodGet, "/healthz")
	rec := do(s, http.MethodGet, "/metrics")
	if !strings.Contains(rec.Body.String(), "finder_http_requests_total 1") {
		t.Fatalf("%s", rec.Body)
	}
}

// Log hygiene: query strings and bodies never reach the access log.
func TestAccessLogOmitsQueryString(t *testing.T) {
	var buf bytes.Buffer
	s := New(logging.New(&buf, slog.LevelInfo), nil)
	do(s, http.MethodGet, "/healthz?identifier=SECRET-MARKER-98765")
	if strings.Contains(buf.String(), "SECRET-MARKER-98765") {
		t.Fatalf("query value leaked: %s", buf.String())
	}
}
