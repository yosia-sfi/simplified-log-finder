package api

import (
	"encoding/json"
	"regexp"
	"testing"
)

// The session carries admin.identifiers so the browser can show the Identifier_Mapping link (F-10).
// It follows the business_admin role on any Project and is only a convenience: the endpoints still
// check the role themselves.
func TestSessionReportsTheIdentifierMappingRole(t *testing.T) {
	e := setup(t)
	bizID := e.addUser(t, "biz", "biz-password-1234")
	e.w.proj[bizID+"|bcas|business_admin"] = true
	accID := e.addUser(t, "acc", "acc-password-1234")
	e.w.proj[accID+"|bcas|access_admin"] = true
	e.addUser(t, "plain", "plain-password-123")

	cases := []struct {
		user, pw    string
		identifiers bool
	}{
		{"biz", "biz-password-1234", true},
		{"acc", "acc-password-1234", false}, // access_admin is a different role
		{"plain", "plain-password-123", false},
	}
	for _, tc := range cases {
		c := &client{t: t, s: e.s}
		rec := c.signIn(tc.user, tc.pw)
		if rec.Code != 200 {
			t.Fatalf("%s: sign-in %d %s", tc.user, rec.Code, rec.Body)
		}
		for name, body := range map[string][]byte{"sign-in": rec.Body.Bytes(), "session": c.do("GET", "/api/v1/session", nil).Body.Bytes()} {
			var got struct {
				Admin *struct{ Identifiers bool } `json:"admin"`
			}
			if err := json.Unmarshal(body, &got); err != nil || got.Admin == nil {
				t.Fatalf("%s %s: no admin object in %s", tc.user, name, body)
			}
			if got.Admin.Identifiers != tc.identifiers {
				t.Errorf("%s %s: admin.identifiers = %v, want %v", tc.user, name, got.Admin.Identifiers, tc.identifiers)
			}
		}
	}
}

// The contract verifier must really enforce a regex rule, otherwise a passing contract proves nothing.
func TestContractVerifierEnforcesRegexRules(t *testing.T) {
	rules := map[string]bodyRule{"$.ts": {re: regexp.MustCompile(`^\d{2}:\d{2}$`)}}
	want := map[string]any{"ts": "15:00"}
	if p := matchBody("$", want, map[string]any{"ts": "16:45"}, rules); len(p) != 0 {
		t.Errorf("a value that matches the pattern was rejected: %v", p)
	}
	if p := matchBody("$", want, map[string]any{"ts": "tomorrow"}, rules); len(p) != 1 {
		t.Errorf("a value that does not match was accepted: %v", p)
	}
	if p := matchBody("$", want, map[string]any{"ts": 1645}, rules); len(p) != 1 {
		t.Errorf("a number where a string is expected was accepted: %v", p)
	}
	if p := matchBody("$", want, map[string]any{}, rules); len(p) != 1 {
		t.Errorf("a missing field was accepted: %v", p)
	}
}
