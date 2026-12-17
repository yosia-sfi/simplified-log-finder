package api

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/identifier"
)

// businessAdmin adds a user with business_admin on bcas and returns a signed-in client.
func (e wave2) businessAdmin(t *testing.T) *client {
	t.Helper()
	id := e.addUser(t, "admin", "a-long-password-1")
	e.w.proj[id+"|bcas|business_admin"] = true
	c := &client{t: t, s: e.s}
	if rec := c.signIn("admin", "a-long-password-1"); rec.Code != 200 {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	return c
}

func TestIdentifierCRUD(t *testing.T) {
	e := setupWave2(t)
	c := e.businessAdmin(t)

	// create
	rec := c.do("POST", "/api/v1/admin/projects/bcas/identifiers",
		map[string]any{"type": "cif", "label": "CIF", "loki_label": "customer_id", "value_format": `^\d{10}$`})
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var created identifier.Identifier
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ID == "" || created.Type != "cif" {
		t.Fatalf("created = %+v", created)
	}

	// list
	if l := c.do("GET", "/api/v1/admin/projects/bcas/identifiers", nil); l.Code != 200 || !bytes.Contains(l.Body.Bytes(), []byte("customer_id")) {
		t.Fatalf("list: %d %s", l.Code, l.Body)
	}

	// patch
	p := c.do("PATCH", "/api/v1/admin/projects/bcas/identifiers/"+created.ID, map[string]any{"label": "Customer ID"})
	if p.Code != 200 || !bytes.Contains(p.Body.Bytes(), []byte("Customer ID")) {
		t.Fatalf("patch: %d %s", p.Code, p.Body)
	}
}

func TestIdentifierInvalidInput422(t *testing.T) {
	e := setupWave2(t)
	c := e.businessAdmin(t)
	rec := c.do("POST", "/api/v1/admin/projects/bcas/identifiers", map[string]any{"label": "CIF", "loki_label": "customer_id"})
	if rec.Code != 422 || !bytes.Contains(rec.Body.Bytes(), []byte("invalid_input")) || !bytes.Contains(rec.Body.Bytes(), []byte("type")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestIdentifierPatchUnknown404(t *testing.T) {
	e := setupWave2(t)
	c := e.businessAdmin(t)
	rec := c.do("PATCH", "/api/v1/admin/projects/bcas/identifiers/nope", map[string]any{"label": "x"})
	if rec.Code != 404 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestIdentifierNeedsBusinessAdmin(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t) // membership only, no business_admin
	if rec := c.do("GET", "/api/v1/admin/projects/bcas/identifiers", nil); rec.Code != 403 {
		t.Fatalf("list: %d", rec.Code)
	}
	if rec := c.do("POST", "/api/v1/admin/projects/bcas/identifiers",
		map[string]any{"type": "cif", "label": "CIF", "loki_label": "customer_id"}); rec.Code != 403 {
		t.Fatalf("create: %d", rec.Code)
	}
}
