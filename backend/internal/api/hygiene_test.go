package api

// Log-hygiene test (Definition of Done item 5, Req 30): nothing a user sends may reach the finder's own
// log. It calls every registered route with a marker string in the path, query, body, Authorization
// header, CSRF header and session cookie, as an anonymous caller and as signed-in admin and PM accounts,
// then fails if the marker appears anywhere in the log. A new route is covered without editing this test.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/binding"
)

const marker = "HYGIENE-MARKER-9c41"

var pathParam = regexp.MustCompile(`:[A-Za-z_]+|\*`)

// markerBodies are well-formed and malformed bodies. Error messages are a common place for echoed input.
var markerBodies = []string{
	`{"username":"` + marker + `","password":"` + marker + `","user":"` + marker + `","environment":"` + marker +
		`","kind":"` + marker + `","endpoint":"http://` + marker + `.example","auth_type":"` + marker +
		`","secret_ref":"` + marker + `","approved_by_lead":"` + marker + `","approved_by_devops":"` + marker +
		`","selectors":{"k":"` + marker + `"},"limits":{"k":"` + marker + `"},"disabled":true,"enabled":true,` +
		`"sentence":"` + marker + `","filters":{"identifier":"` + marker + `"}}`,
	`{"password":"` + marker,        // truncated JSON
	`not json at all ` + marker,     // not JSON
	`["` + marker + `"]`,            // wrong JSON type
	`{"disabled":"` + marker + `"}`, // wrong field type
}

func TestNoRequestContentReachesTheLog(t *testing.T) {
	var logBuf bytes.Buffer
	pw := newPactWorldLog(t, &logBuf)
	e := pw.env

	// Accounts: an admin with access_admin on bcas, a PM, and a plain user.
	_, err := pw.bindings.Create(context.Background(), "root", "bcas", binding.Binding{
		Environment: "uat", Kind: "loki", Endpoint: "http://loki.example:3100", AuthType: "none",
		Selectors: json.RawMessage(`{}`), Limits: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	adminID := e.addUser(t, "hyg-admin", "admin-password-123")
	e.w.proj[adminID+"|bcas|access_admin"] = true
	pmID := e.addUser(t, "hyg-pm", "pm-password-12345")
	e.w.global[pmID+"|pm"] = true
	userID := e.addUser(t, "hyg-user", "user-password-1234")
	e.w.member[userID+"|bcas|uat"] = true

	clients := map[string]*client{"anonymous": {t: t, s: e.s}}
	for name, cred := range map[string][2]string{
		"admin": {"hyg-admin", "admin-password-123"},
		"pm":    {"hyg-pm", "pm-password-12345"},
		"user":  {"hyg-user", "user-password-1234"},
	} {
		c := &client{t: t, s: e.s}
		if rec := c.signIn(cred[0], cred[1]); rec.Code != 200 {
			t.Fatalf("%s sign-in: %d %s", name, rec.Code, rec.Body)
		}
		clients[name] = c
	}
	logBuf.Reset() // the sign-ins above are part of setup

	routes := e.s.Echo.Routes()
	if len(routes) < 10 {
		t.Fatalf("only %d routes found; the test would prove little", len(routes))
	}

	calls := 0
	for _, c := range clients {
		for _, r := range routes {
			path := pathParam.ReplaceAllString(r.Path, marker)
			for _, withRealToken := range []bool{false, true} {
				for _, body := range markerBodies {
					if r.Method == "GET" && body != markerBodies[0] {
						continue // GET carries no body
					}
					req := httptest.NewRequest(r.Method, path+"?q="+marker+"&filter="+marker, strings.NewReader(body))
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("Authorization", "Bearer "+marker)
					if c.cookie != nil {
						req.AddCookie(c.cookie)
					} else {
						req.Header.Set("Cookie", cookieName+"="+marker)
					}
					if withRealToken && c.csrf != "" {
						req.Header.Set("X-CSRF-Token", c.csrf)
					} else {
						req.Header.Set("X-CSRF-Token", marker)
					}
					rec := httptest.NewRecorder()
					e.s.Echo.ServeHTTP(rec, req)
					calls++
				}
			}
		}
	}

	out := logBuf.String()
	if calls < 100 {
		t.Fatalf("only %d calls made", calls)
	}
	if !strings.Contains(out, `"request"`) {
		t.Fatalf("the access log recorded nothing, so this test proves nothing:\n%s", out)
	}
	if i := strings.Index(out, marker); i >= 0 {
		from := i - 200
		if from < 0 {
			from = 0
		}
		to := i + 200
		if to > len(out) {
			to = len(out)
		}
		t.Fatalf("request content reached the log (%d calls). Around the first hit:\n%s", calls, out[from:to])
	}
}
