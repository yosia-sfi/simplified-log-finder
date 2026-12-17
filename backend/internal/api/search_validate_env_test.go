package api

import (
	"encoding/json"
	"testing"
)

// The frontend calls filters/validate with the Filter_Set alone (contract A1, no Environment).
// Validate never touches a Source, so it must work for any member of the Project (N-047).

func validateReqBody(topEnv, fsEnv string) map[string]any {
	fs := map[string]any{
		"time":        map[string]any{"kind": "exact", "at": "2026-11-20T15:00:33+07:00"},
		"identifiers": []map[string]any{{"type": "cif", "value": "1234567890"}},
	}
	if fsEnv != "" {
		fs["environment"] = fsEnv
	}
	body := map[string]any{"filter_set": fs}
	if topEnv != "" {
		body["environment"] = topEnv
	}
	return body
}

func TestValidateWithoutEnvironmentWorksForAnyMember(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/filters/validate", validateReqBody("", ""))
	if rec.Code != 200 {
		t.Fatalf("member without an Environment in the request: %d %s", rec.Code, rec.Body)
	}
}

func TestValidateWithoutEnvironmentIsDeniedAndAuditedForNonMember(t *testing.T) {
	e := setupWave2(t)
	e.addUser(t, "bob", "b-long-password-1")
	c := &client{t: t, s: e.s}
	if rec := c.signIn("bob", "b-long-password-1"); rec.Code != 200 {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	rec := c.do("POST", "/api/v1/projects/bcas/filters/validate", validateReqBody("", ""))
	if rec.Code != 403 {
		t.Fatalf("non-member: %d %s, want 403", rec.Code, rec.Body)
	}
	if !contains(e.actions(), "access.denied") {
		t.Errorf("the denial was not audited: %v", e.actions())
	}
}

func TestValidateNamedEnvironmentNeedsMembershipOfThatEnvironment(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t) // member of uat only
	if rec := c.do("POST", "/api/v1/projects/bcas/filters/validate", validateReqBody("uat", "")); rec.Code != 200 {
		t.Errorf("uat named at the top level: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("POST", "/api/v1/projects/bcas/filters/validate", validateReqBody("", "uat")); rec.Code != 200 {
		t.Errorf("uat named inside filter_set: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("POST", "/api/v1/projects/bcas/filters/validate", validateReqBody("rc", "")); rec.Code != 403 {
		t.Errorf("rc is not granted: %d %s, want 403", rec.Code, rec.Body)
	}
}

func TestValidateEnvironmentMismatchIs422(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/filters/validate", validateReqBody("uat", "rc"))
	if rec.Code != 422 {
		t.Fatalf("mismatch: %d %s, want 422", rec.Code, rec.Body)
	}
	var got struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Error.Code != "invalid_filter" {
		t.Errorf("code = %q, want invalid_filter", got.Error.Code)
	}
}

// A vague time that was not confirmed answers 409 with the window to confirm (Req 9.1, F-1).
func TestSearchVagueNotConfirmedCarriesTheProposedWindow(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "vague", "2026-11-20T15:00:00+07:00", false))
	if rec.Code != 409 {
		t.Fatalf("vague, not confirmed: %d %s, want 409", rec.Code, rec.Body)
	}
	var got struct {
		Error struct {
			Code    string
			Details struct {
				WindowWIB   struct{ From, To string } `json:"window_wib"`
				AssumedDate *bool                     `json:"assumed_date"`
			}
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error.Code != "confirmation_required" {
		t.Errorf("code = %q", got.Error.Code)
	}
	if got.Error.Details.WindowWIB.From != "2026-11-20T14:30:00+07:00" || got.Error.Details.WindowWIB.To != "2026-11-20T15:30:00+07:00" {
		t.Errorf("proposed window = %+v, want 14:30 to 15:30 WIB (at +/- 30 min)", got.Error.Details.WindowWIB)
	}
	if got.Error.Details.AssumedDate == nil || *got.Error.Details.AssumedDate {
		t.Errorf("assumed_date = %v, want false for a full date-time", got.Error.Details.AssumedDate)
	}
}

// A vague time without a date-time has nothing to propose, so the search needs a window.
func TestSearchVagueWithoutDateTimeNeedsAWindow(t *testing.T) {
	e := setupWave2(t)
	c := e.aliceSignedIn(t)
	rec := c.do("POST", "/api/v1/projects/bcas/searches", searchBody("manual", "vague", "", false))
	if rec.Code != 422 {
		t.Fatalf("vague without at: %d %s, want 422", rec.Code, rec.Body)
	}
	var got struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Error.Code != "window_required" {
		t.Errorf("code = %q, want window_required", got.Error.Code)
	}
}
