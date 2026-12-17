package api

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/access"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/connector"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/identifier"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/logging"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/query"
)

// wave2 is a test server with the Wave 2 endpoints mounted and a fake Source the test can shape.
type wave2 struct {
	env
	fake    *connector.Fake
	history *query.MemHistory
	idents  *identifier.MemStore
}

func setupWave2(t *testing.T) wave2 {
	t.Helper()
	w := newWorld()
	al := audit.New(audit.NewMemStore())
	fake := &connector.Fake{}
	hist := query.NewMemHistory()
	ids := identifier.NewMemStore()
	s := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), nil)
	s.Mount(Deps{Users: w, Sessions: access.NewSessions(w.sessions, w, 30*time.Minute), Grants: w,
		GrantAdmin: w, Audit: al, Identifiers: identifier.NewService(ids, auditAdapter{al}),
		Search: query.NewService(fake, query.DefaultCap), History: hist,
		ArgonParams: fastArgon, CookieSecure: true})
	return wave2{env{w, s, al}, fake, hist, ids}
}

// aliceSignedIn adds alice with uat membership in bcas and returns a signed-in client.
func (e wave2) aliceSignedIn(t *testing.T) *client {
	t.Helper()
	id := e.addUser(t, "alice", "a-long-password-1")
	e.w.member[id+"|bcas|uat"] = true
	c := &client{t: t, s: e.s}
	if rec := c.signIn("alice", "a-long-password-1"); rec.Code != 200 {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	return c
}

func searchBody(mode, kind, at string, confirmed bool) map[string]any {
	fsObj := map[string]any{"time": map[string]any{"kind": kind, "at": at}, "environment": "uat",
		"identifiers": []map[string]any{{"type": "cif", "value": "1234567890"}}}
	return map[string]any{"environment": "uat", "mode": mode, "filter_set": fsObj, "confirmed": confirmed}
}

func TestSearchHappyPathReturnsLinesAndRecordsHistory(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	e.fake.Lines = []connector.Line{{Raw: "x"}, {Raw: "y"}, {Raw: "z"}}
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "exact", "2026-11-20T15:00:33+07:00", true))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var r searchResp
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if len(r.Lines) != 3 || r.NothingFound || r.MoreAvailable || r.Partial {
		t.Fatalf("resp = %+v", r)
	}
	if r.SearchID == "" || r.WindowWIB.From == "" || len(r.Sources) != 1 || !r.Sources[0].OK {
		t.Fatalf("resp = %+v", r)
	}
	// History recorded.
	if h := c.do("GET", "/api/v1/projects/bcas/searches/history", nil); h.Code != 200 {
		t.Fatalf("history: %d %s", h.Code, h.Body)
	} else {
		var hist []historyView
		_ = json.Unmarshal(h.Body.Bytes(), &hist)
		if len(hist) != 1 || hist[0].SearchID != r.SearchID {
			t.Fatalf("history = %+v", hist)
		}
	}
}

func TestSearchNothingFound(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "exact", "2026-11-20T15:00:33+07:00", true))
	var r searchResp
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if rec.Code != 200 || !r.NothingFound || len(r.Lines) != 0 {
		t.Fatalf("%d %+v", rec.Code, r)
	}
}

func TestSearchMoreThanCap(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	e.fake.Lines = []connector.Line{{Raw: "a"}}
	e.fake.MoreAvailable = true
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "exact", "2026-11-20T15:00:33+07:00", true))
	var r searchResp
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if rec.Code != 200 || !r.MoreAvailable {
		t.Fatalf("%d %+v", rec.Code, r)
	}
}

func TestSearchTimeoutIsPartial(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	e.fake.Err = connector.ErrTimeout
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "exact", "2026-11-20T15:00:33+07:00", true))
	var r searchResp
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if rec.Code != 200 || !r.Partial || r.Sources[0].OK {
		t.Fatalf("%d %+v", rec.Code, r)
	}
}

func TestSearchBusyReturns429(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	e.fake.Err = connector.ErrBusy
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "exact", "2026-11-20T15:00:33+07:00", true))
	if rec.Code != 429 || !bytes.Contains(rec.Body.Bytes(), []byte("source_busy")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestSearchVagueNotConfirmed409(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "vague", "2026-11-20T15:00:33+07:00", false))
	if rec.Code != 409 || !bytes.Contains(rec.Body.Bytes(), []byte("confirmation_required")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestSearchWindowTooLarge422(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	body := map[string]any{"environment": "uat", "mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "uat",
			"time": map[string]any{"kind": "exact", "from": "2026-11-20T00:00:00+07:00", "to": "2026-11-25T00:00:00+07:00"}}}
	rec := c.do("POST", "/api/v1/projects/bcas/searches", body)
	if rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("window_too_large")) || !bytes.Contains(rec.Body.Bytes(), []byte("max_hours")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestSearchWindowRequiredAndMissingFilters(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	// identifier present, no time → window_required
	withID := map[string]any{"environment": "uat", "mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "uat", "time": map[string]any{"kind": "none"},
			"identifiers": []map[string]any{{"type": "cif", "value": "1"}}}}
	if rec := c.do("POST", "/api/v1/projects/bcas/searches", withID); rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("window_required")) {
		t.Fatalf("window_required: %d %s", rec.Code, rec.Body)
	}
	// nothing at all → missing_filters
	empty := map[string]any{"environment": "uat", "mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "uat", "time": map[string]any{"kind": "none"}}}
	if rec := c.do("POST", "/api/v1/projects/bcas/searches", empty); rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("missing_filters")) {
		t.Fatalf("missing_filters: %d %s", rec.Code, rec.Body)
	}
}

func TestSearchRejectsUnknownMode(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("robot", "exact", "2026-11-20T15:00:33+07:00", true))
	if rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("invalid_filter")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestSearchAcceptsNaturalLanguageMode(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("natural_language", "exact", "2026-11-20T15:00:33+07:00", true))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestSearchDeniedWithoutMembership(t *testing.T) {
	e := setupWave2(t)
	e.addUser(t, "bob", "b-long-password-2")
	c := &client{t: t, s: e.s}
	c.signIn("bob", "b-long-password-2")
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "exact", "2026-11-20T15:00:33+07:00", true))
	if rec.Code != 403 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestValidateFiltersWarnsAndRejects(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	// vague time → 200 with a warning
	ok := c.do("POST", "/api/v1/projects/bcas/filters/validate",
		map[string]any{"filter_set": map[string]any{"environment": "uat", "time": map[string]any{"kind": "vague"}}})
	if ok.Code != 200 || !bytes.Contains(ok.Body.Bytes(), []byte("warnings")) || !bytes.Contains(ok.Body.Bytes(), []byte("confirmation")) {
		t.Fatalf("validate warn: %d %s", ok.Code, ok.Body)
	}
	// unknown time kind → 422 invalid_filter
	bad := c.do("POST", "/api/v1/projects/bcas/filters/validate",
		map[string]any{"filter_set": map[string]any{"environment": "uat", "time": map[string]any{"kind": "whenever"}}})
	if bad.Code != 422 || !bytes.Contains(bad.Body.Bytes(), []byte("invalid_filter")) {
		t.Fatalf("validate bad: %d %s", bad.Code, bad.Body)
	}
}

func TestHistoryDeniedWithoutProjectMembership(t *testing.T) {
	e := setupWave2(t)
	e.addUser(t, "bob", "b-long-password-2")
	c := &client{t: t, s: e.s}
	c.signIn("bob", "b-long-password-2")
	if rec := c.do("GET", "/api/v1/projects/bcas/searches/history", nil); rec.Code != 403 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
