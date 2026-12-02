package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/logging"
)

func TestSPAServedWithFallbackAndAPIUntouched(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>app</html>"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "assets", "a.js"), []byte("console.log(1)"), 0o644)

	s := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), nil)
	s.ServeSPA(dir)

	if rec := do(s, http.MethodGet, "/admin/users"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "app") {
		t.Fatalf("client route: %d %s", rec.Code, rec.Body)
	}
	if rec := do(s, http.MethodGet, "/assets/a.js"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("asset: %d", rec.Code)
	}
	if rec := do(s, http.MethodGet, "/api/v1/nope"); rec.Code != 404 || !strings.Contains(rec.Body.String(), `"not_found"`) {
		t.Fatalf("unknown API path must stay a JSON 404: %d %s", rec.Code, rec.Body)
	}
	if rec := do(s, http.MethodGet, "/healthz"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("healthz: %d", rec.Code)
	}
	if rec := do(s, http.MethodGet, "/../../etc/passwd"); strings.Contains(rec.Body.String(), "root:") {
		t.Fatal("path traversal")
	}
}
