package api

import (
	"encoding/json"
	"testing"
)

// The session tells the browser which admin links to show (N-037). It must follow the real roles.
func TestSessionReportsWhichAdminScreensAreAllowed(t *testing.T) {
	e := setup(t)
	adminID := e.addUser(t, "adm", "admin-password-123")
	e.w.proj[adminID+"|bcas|access_admin"] = true
	pmID := e.addUser(t, "pm1", "pm-password-12345")
	e.w.global[pmID+"|pm"] = true
	saID := e.addUser(t, "sa1", "sa-password-12345")
	e.w.global[saID+"|system_architect"] = true
	e.addUser(t, "plain", "plain-password-123")

	cases := []struct {
		user, pw      string
		access, audit bool
	}{
		{"adm", "admin-password-123", true, false},
		{"pm1", "pm-password-12345", false, true},
		{"sa1", "sa-password-12345", false, true},
		{"plain", "plain-password-123", false, false},
	}
	for _, tc := range cases {
		c := &client{t: t, s: e.s}
		rec := c.signIn(tc.user, tc.pw)
		if rec.Code != 200 {
			t.Fatalf("%s: sign-in %d %s", tc.user, rec.Code, rec.Body)
		}
		for name, body := range map[string][]byte{"sign-in": rec.Body.Bytes(), "session": c.do("GET", "/api/v1/session", nil).Body.Bytes()} {
			var got struct {
				Admin *struct{ Access, Audit bool } `json:"admin"`
			}
			if err := json.Unmarshal(body, &got); err != nil || got.Admin == nil {
				t.Fatalf("%s %s: no admin object in %s", tc.user, name, body)
			}
			if got.Admin.Access != tc.access || got.Admin.Audit != tc.audit {
				t.Errorf("%s %s: admin = %+v, want access=%v audit=%v", tc.user, name, *got.Admin, tc.access, tc.audit)
			}
		}
	}
}

// Hiding a link must not be the only protection: a plain account is still refused by the endpoints.
func TestHiddenAdminLinksAreStillEnforcedByTheServer(t *testing.T) {
	e := setup(t)
	e.addUser(t, "plain", "plain-password-123")
	c := &client{t: t, s: e.s}
	if rec := c.signIn("plain", "plain-password-123"); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	for _, p := range []string{"/api/v1/admin/users", "/api/v1/audit"} {
		if rec := c.do("GET", p, nil); rec.Code != 403 {
			t.Errorf("GET %s: %d, want 403", p, rec.Code)
		}
	}
}
