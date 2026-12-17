package api

import (
	"bytes"
	"context"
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

// seedCIF adds a cif Identifier_Mapping (10 digits) to the Project so identifier validation is active.
func (e wave2) seedCIF(t *testing.T) {
	t.Helper()
	if _, err := e.idents.Create(context.Background(), "bcas",
		identifier.Identifier{Type: "cif", Label: "CIF", LokiLabel: "customer_id", ValueFormat: `^\d{10}$`}); err != nil {
		t.Fatalf("seed cif: %v", err)
	}
}

// Decision 1 / review finding #1: a request whose environment and filter_set.environment disagree is
// rejected before any Source call, so the authorized Environment is always the queried one.
func TestSearchRejectsEnvironmentMismatch(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	body := map[string]any{"environment": "uat", "mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "rc", "time": map[string]any{"kind": "exact", "at": "2026-11-20T15:00:33+07:00"}}}
	rec := c.do("POST", "/api/v1/projects/bcas/searches", body)
	if rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("invalid_filter")) || !bytes.Contains(rec.Body.Bytes(), []byte("environment")) {
		t.Fatalf("want 422 invalid_filter naming environment, got %d %s", rec.Code, rec.Body)
	}
}

// Finding #3: a request that carries the Environment only inside filter_set is still authorized for
// an entitled user (the canonical Environment is used for both authorize and query).
func TestSearchEnvironmentOnlyInFilterSetIsAllowed(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	body := map[string]any{"mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "uat", "time": map[string]any{"kind": "exact", "at": "2026-11-20T15:00:33+07:00"}}}
	if rec := c.do("POST", "/api/v1/projects/bcas/searches", body); rec.Code != 200 {
		t.Fatalf("want 200, got %d %s", rec.Code, rec.Body)
	}
}

// With a configured Identifier_Mapping, a value outside its value_format is rejected on both the
// validate and the search endpoints (Req 6.5); a matching value is accepted.
func TestIdentifierValidationAgainstMapping(t *testing.T) {
	e := setupWave2(t)
	e.seedCIF(t)
	c := e.aliceSignedIn(t)

	bad := map[string]any{"environment": "uat", "mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "uat", "time": map[string]any{"kind": "exact", "at": "2026-11-20T15:00:33+07:00"},
			"identifiers": []map[string]any{{"type": "cif", "value": "not-ten-digits"}}}}
	if rec := c.do("POST", "/api/v1/projects/bcas/searches", bad); rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("invalid_filter")) {
		t.Fatalf("bad cif on search: want 422 invalid_filter, got %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("POST", "/api/v1/projects/bcas/filters/validate",
		map[string]any{"filter_set": map[string]any{"environment": "uat", "identifiers": []map[string]any{{"type": "cif", "value": "abc"}}}}); rec.Code != 422 {
		t.Fatalf("bad cif on validate: want 422, got %d %s", rec.Code, rec.Body)
	}
	// A valid 10-digit CIF passes (reaches the fake Source → 200).
	good := map[string]any{"environment": "uat", "mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "uat", "time": map[string]any{"kind": "exact", "at": "2026-11-20T15:00:33+07:00"},
			"identifiers": []map[string]any{{"type": "cif", "value": "1234567890"}}}}
	if rec := c.do("POST", "/api/v1/projects/bcas/searches", good); rec.Code != 200 {
		t.Fatalf("good cif: want 200, got %d %s", rec.Code, rec.Body)
	}
}

type stubParams struct{ p query.Params }

func (s stubParams) ParamsFor(context.Context, string) query.Params { return s.p }

// The per-Project max_range comes from the params provider: a 2-hour limit rejects a 3-hour window
// with details.max_hours = 2 (Step 2 decision 3).
func TestSearchUsesPerProjectMaxRange(t *testing.T) {
	w := newWorld()
	al := audit.New(audit.NewMemStore())
	s := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), nil)
	pp := stubParams{p: func() query.Params { d := query.DefaultParams(); d.MaxRange = 2 * time.Hour; return d }()}
	s.Mount(Deps{Users: w, Sessions: access.NewSessions(w.sessions, w, 30*time.Minute), Grants: w,
		GrantAdmin: w, Audit: al, Search: query.NewService(&connector.Fake{}, query.DefaultCap),
		History: query.NewMemHistory(), Params: pp, ArgonParams: fastArgon, CookieSecure: true})

	id := (env{w, s, al}).addUser(t, "alice", "a-long-password-1")
	w.member[id+"|bcas|uat"] = true
	c := &client{t: t, s: s}
	if rec := c.signIn("alice", "a-long-password-1"); rec.Code != 200 {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	body := map[string]any{"environment": "uat", "mode": "manual", "confirmed": true,
		"filter_set": map[string]any{"environment": "uat",
			"time": map[string]any{"kind": "exact", "from": "2026-11-20T00:00:00+07:00", "to": "2026-11-20T03:00:00+07:00"}}}
	rec := c.do("POST", "/api/v1/projects/bcas/searches", body)
	if rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("window_too_large")) {
		t.Fatalf("want 422 window_too_large, got %d %s", rec.Code, rec.Body)
	}
	var envlope struct {
		Error struct {
			Details struct {
				MaxHours int `json:"max_hours"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &envlope)
	if envlope.Error.Details.MaxHours != 2 {
		t.Fatalf("max_hours = %d, want 2", envlope.Error.Details.MaxHours)
	}
}
