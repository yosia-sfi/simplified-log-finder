package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/access"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/logging"
)

var fastArgon = access.ArgonParams{MemoryKiB: 64, Iterations: 1, Parallelism: 1}

// world is one in-memory implementation of every store interface the handlers use.
type world struct {
	users    map[string]*access.User // by id
	member   map[string]bool         // user|project|env
	unmask   map[string]bool
	proj     map[string]bool // user|project|role
	global   map[string]bool // user|role
	envs     map[string][]string
	sessions *access.MemSessionStore
	n        int
}

func newWorld() *world {
	return &world{users: map[string]*access.User{}, member: map[string]bool{}, unmask: map[string]bool{},
		proj: map[string]bool{}, global: map[string]bool{}, envs: map[string][]string{"bcas": {"uat", "rc"}, "other": {"uat"}},
		sessions: access.NewMemSessionStore()}
}

// UserStore
func (w *world) ByUsername(_ context.Context, name string) (access.User, error) {
	for _, u := range w.users {
		if u.Username == name {
			return *u, nil
		}
	}
	return access.User{}, access.ErrNoUser
}
func (w *world) Create(_ context.Context, name, hash string) (access.User, error) {
	for _, u := range w.users {
		if u.Username == name {
			return access.User{}, access.ErrUserExists
		}
	}
	w.n++
	u := &access.User{ID: fmt.Sprintf("u%d", w.n), Username: name, PasswordHash: hash}
	w.users[u.ID] = u
	return *u, nil
}
func (w *world) List(context.Context) ([]access.User, error) {
	var out []access.User
	for _, u := range w.users {
		out = append(out, *u)
	}
	return out, nil
}
func (w *world) SetDisabled(ctx context.Context, id string, d bool) error {
	u, ok := w.users[id]
	if !ok {
		return access.ErrNoUser
	}
	u.Disabled = d
	if d {
		return w.sessions.DeleteByUser(ctx, id)
	}
	return nil
}
func (w *world) Count(context.Context) (int, error)       { return len(w.users), nil }
func (w *world) MarkSignin(context.Context, string) error { return nil }

// Grants
func (w *world) Disabled(_ context.Context, id string) (bool, error) {
	u, ok := w.users[id]
	return !ok || u.Disabled, nil
}
func (w *world) HasMembership(_ context.Context, u, p, e string) (bool, error) {
	return w.member[u+"|"+p+"|"+e], nil
}
func (w *world) HasUnmaskGrant(_ context.Context, u, p, e string) (bool, error) {
	return w.unmask[u+"|"+p+"|"+e], nil
}
func (w *world) HasProjectRole(_ context.Context, u, p, r string) (bool, error) {
	return w.proj[u+"|"+p+"|"+r], nil
}
func (w *world) HasAnyProjectRole(_ context.Context, u, r string) (bool, error) {
	for k, v := range w.proj {
		if v && strings.HasPrefix(k, u+"|") && strings.HasSuffix(k, "|"+r) {
			return true, nil
		}
	}
	return false, nil
}
func (w *world) HasGlobalRole(_ context.Context, u, r string) (bool, error) {
	return w.global[u+"|"+r], nil
}

// GrantAdmin
func (w *world) AddGrant(_ context.Context, k access.GrantKind, u, p, e, _ string) error {
	if _, ok := w.users[u]; !ok {
		return access.ErrNoTarget
	}
	if k == access.GrantUnmask {
		w.unmask[u+"|"+p+"|"+e] = true
	} else {
		w.member[u+"|"+p+"|"+e] = true
	}
	return nil
}
func (w *world) RemoveGrant(_ context.Context, k access.GrantKind, u, p, e string) error {
	if k == access.GrantUnmask {
		delete(w.unmask, u+"|"+p+"|"+e)
	} else {
		delete(w.member, u+"|"+p+"|"+e)
	}
	return nil
}
func (w *world) ProjectsFor(_ context.Context, u string) ([]access.ProjectView, error) {
	var out []access.ProjectView
	for _, p := range []string{"bcas", "other"} {
		pv := access.ProjectView{Code: p, Name: strings.ToUpper(p), Environments: []access.EnvView{}}
		for _, e := range w.envs[p] {
			if w.member[u+"|"+p+"|"+e] {
				pv.Environments = append(pv.Environments, access.EnvView{Name: e, State: "available"})
			}
		}
		if len(pv.Environments) > 0 {
			out = append(out, pv)
		}
	}
	return out, nil
}

type client struct {
	t      *testing.T
	s      *Server
	cookie *http.Cookie
	csrf   string
}

func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.s.Echo.ServeHTTP(rec, req)
	return rec
}

func (c *client) signIn(user, pw string) *httptest.ResponseRecorder {
	rec := c.do("POST", "/api/v1/session", map[string]string{"username": user, "password": pw})
	if rec.Code == 200 {
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == cookieName {
				c.cookie = ck
			}
		}
		var r sessionResp
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		c.csrf = r.CSRFToken
	}
	return rec
}

type env struct {
	w   *world
	s   *Server
	log *audit.Log
}

func setup(t *testing.T) env {
	t.Helper()
	w := newWorld()
	al := audit.New(audit.NewMemStore())
	s := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), nil)
	s.Mount(Deps{Users: w, Sessions: access.NewSessions(w.sessions, w, 30*time.Minute), Grants: w,
		GrantAdmin: w, Audit: al, ArgonParams: fastArgon, CookieSecure: true})
	return env{w, s, al}
}

func (e env) addUser(t *testing.T, name, pw string) string {
	t.Helper()
	h, _ := access.HashPassword(pw, fastArgon)
	u, err := e.w.Create(context.Background(), name, h)
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func (e env) actions() []string {
	rows, _ := e.log.Rows(context.Background())
	var out []string
	for _, r := range rows {
		out = append(out, r.Action)
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func TestSignInShowsOnlyGrantedProjectsAndEnvironments(t *testing.T) {
	e := setup(t)
	id := e.addUser(t, "alice", "a-long-password-1")
	e.w.member[id+"|bcas|uat"] = true
	c := &client{t: t, s: e.s}
	rec := c.signIn("alice", "a-long-password-1")
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var r sessionResp
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if len(r.Projects) != 1 || r.Projects[0].Code != "bcas" || len(r.Projects[0].Environments) != 1 || r.Projects[0].Environments[0].Name != "uat" {
		t.Fatalf("projects = %+v", r.Projects)
	}
	ck := c.cookie
	if !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie flags: %+v", ck)
	}
}

func TestSignInFailureIsGenericAndAudited(t *testing.T) {
	e := setup(t)
	e.addUser(t, "alice", "a-long-password-1")
	c := &client{t: t, s: e.s}
	bad1 := c.signIn("alice", "wrong-password-xx")
	bad2 := c.signIn("nobody", "wrong-password-xx")
	if bad1.Code != 401 || bad2.Code != 401 || bad1.Body.String() != bad2.Body.String() {
		t.Fatalf("responses differ: %d %s / %d %s", bad1.Code, bad1.Body, bad2.Code, bad2.Body)
	}
	if !strings.Contains(bad1.Body.String(), "invalid_credentials") {
		t.Fatal(bad1.Body)
	}
	n := 0
	for _, a := range e.actions() {
		if a == "signin.failure" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("signin.failure audited %d times, want 2", n)
	}
}

func TestDisablingAnAccountEndsItsSessionOnTheNextRequest(t *testing.T) {
	e := setup(t)
	admin := e.addUser(t, "admin", "a-long-password-1")
	e.w.proj[admin+"|bcas|access_admin"] = true
	bob := e.addUser(t, "bob", "b-long-password-2")
	e.w.member[bob+"|bcas|uat"] = true

	b := &client{t: t, s: e.s}
	b.signIn("bob", "b-long-password-2")
	if rec := b.do("GET", "/api/v1/session", nil); rec.Code != 200 {
		t.Fatalf("before: %d", rec.Code)
	}
	a := &client{t: t, s: e.s}
	a.signIn("admin", "a-long-password-1")
	if rec := a.do("PATCH", "/api/v1/admin/users/"+bob, map[string]bool{"disabled": true}); rec.Code != 204 {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body)
	}
	if rec := b.do("GET", "/api/v1/session", nil); rec.Code != 401 {
		t.Fatalf("after disable: %d, want 401", rec.Code)
	}
	if rec := (&client{t: t, s: e.s}).signIn("bob", "b-long-password-2"); rec.Code != 403 {
		t.Fatalf("disabled sign-in: %d, want 403", rec.Code)
	}
}

func TestGrantAndRevokeAreAuditedAndTakeEffectImmediately(t *testing.T) {
	e := setup(t)
	admin := e.addUser(t, "admin", "a-long-password-1")
	e.w.proj[admin+"|bcas|access_admin"] = true
	bob := e.addUser(t, "bob", "b-long-password-2")

	a := &client{t: t, s: e.s}
	a.signIn("admin", "a-long-password-1")
	b := &client{t: t, s: e.s}
	b.signIn("bob", "b-long-password-2")

	if rec := b.do("GET", "/api/v1/projects/bcas/environments", nil); rec.Code != 403 {
		t.Fatalf("no grant yet: %d", rec.Code)
	}
	g := map[string]string{"user": bob, "environment": "uat", "kind": "membership"}
	if rec := a.do("PUT", "/api/v1/admin/projects/bcas/grants", g); rec.Code != 204 {
		t.Fatalf("grant: %d %s", rec.Code, rec.Body)
	}
	if rec := b.do("GET", "/api/v1/projects/bcas/environments", nil); rec.Code != 200 {
		t.Fatalf("after grant: %d", rec.Code)
	}
	if rec := a.do("DELETE", "/api/v1/admin/projects/bcas/grants", g); rec.Code != 204 {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if rec := b.do("GET", "/api/v1/projects/bcas/environments", nil); rec.Code != 403 {
		t.Fatalf("after revoke: %d, want 403 on the next request", rec.Code)
	}
	acts := e.actions()
	for _, want := range []string{"grant.add", "grant.remove", "access.denied", "signin.success"} {
		if !contains(acts, want) {
			t.Errorf("audit lacks %s: %v", want, acts)
		}
	}
}

func TestAccessDeniedCarriesNoContent(t *testing.T) {
	e := setup(t)
	bob := e.addUser(t, "bob", "b-long-password-2")
	e.w.member[bob+"|other|uat"] = true
	b := &client{t: t, s: e.s}
	b.signIn("bob", "b-long-password-2")
	rec := b.do("GET", "/api/v1/projects/bcas/environments", nil)
	if rec.Code != 403 || strings.Contains(rec.Body.String(), "uat") || strings.Contains(rec.Body.String(), "rc") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestAdminEndpointsNeedAccessAdmin(t *testing.T) {
	e := setup(t)
	e.addUser(t, "bob", "b-long-password-2")
	b := &client{t: t, s: e.s}
	b.signIn("bob", "b-long-password-2")
	if rec := b.do("GET", "/api/v1/admin/users", nil); rec.Code != 403 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := b.do("POST", "/api/v1/admin/users", map[string]string{"username": "x", "password": "long-enough-pw-1"}); rec.Code != 403 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := b.do("GET", "/api/v1/audit", nil); rec.Code != 403 {
		t.Fatalf("%d", rec.Code)
	}
}

func TestStateChangingCallsNeedCSRFToken(t *testing.T) {
	e := setup(t)
	admin := e.addUser(t, "admin", "a-long-password-1")
	e.w.proj[admin+"|bcas|access_admin"] = true
	a := &client{t: t, s: e.s}
	a.signIn("admin", "a-long-password-1")
	a.csrf = ""
	if rec := a.do("POST", "/api/v1/admin/users", map[string]string{"username": "x", "password": "long-enough-pw-1"}); rec.Code != 403 || !strings.Contains(rec.Body.String(), "csrf") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestUnauthenticatedRequestsAreRejected(t *testing.T) {
	e := setup(t)
	c := &client{t: t, s: e.s}
	for _, p := range []string{"/api/v1/session", "/api/v1/projects/bcas/environments", "/api/v1/admin/users", "/api/v1/audit"} {
		if rec := c.do("GET", p, nil); rec.Code != 401 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestCreateUserValidatesAndStoresArgonHash(t *testing.T) {
	e := setup(t)
	admin := e.addUser(t, "admin", "a-long-password-1")
	e.w.proj[admin+"|bcas|access_admin"] = true
	a := &client{t: t, s: e.s}
	a.signIn("admin", "a-long-password-1")
	if rec := a.do("POST", "/api/v1/admin/users", map[string]string{"username": "x", "password": "short"}); rec.Code != 422 {
		t.Fatalf("short password: %d", rec.Code)
	}
	rec := a.do("POST", "/api/v1/admin/users", map[string]string{"username": "carol", "password": "long-enough-pw-1"})
	if rec.Code != 201 || strings.Contains(rec.Body.String(), "argon2") || strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	u, _ := e.w.ByUsername(context.Background(), "carol")
	if !strings.HasPrefix(u.PasswordHash, "$argon2id$") {
		t.Fatal("password not hashed with argon2id")
	}
	if rec := a.do("POST", "/api/v1/admin/users", map[string]string{"username": "carol", "password": "long-enough-pw-1"}); rec.Code != 409 {
		t.Fatalf("duplicate: %d", rec.Code)
	}
}

func TestAuditReadableByPMOnlyAndChainIsValid(t *testing.T) {
	e := setup(t)
	pm := e.addUser(t, "pm", "p-long-password-3")
	e.w.global[pm+"|pm"] = true
	c := &client{t: t, s: e.s}
	c.signIn("pm", "p-long-password-3")
	rec := c.do("GET", "/api/v1/audit", nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if res, _ := e.log.Verify(context.Background()); !res.OK {
		t.Fatalf("chain: %+v", res)
	}
}

// Log hygiene: the password never reaches the finder's own log.
func TestPasswordNeverInLogs(t *testing.T) {
	w := newWorld()
	var buf bytes.Buffer
	s := New(logging.New(&buf, slog.LevelDebug), nil)
	s.Mount(Deps{Users: w, Sessions: access.NewSessions(w.sessions, w, time.Minute), Grants: w, GrantAdmin: w,
		Audit: audit.New(audit.NewMemStore()), ArgonParams: fastArgon})
	c := &client{t: t, s: s}
	c.signIn("alice", "SECRET-MARKER-pw-777")
	if strings.Contains(buf.String(), "SECRET-MARKER-pw-777") {
		t.Fatalf("password leaked: %s", buf.String())
	}
}
