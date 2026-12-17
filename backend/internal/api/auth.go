package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/access"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/binding"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/identifier"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/query"
)

const cookieName = "finder_session"

// Deps are the collaborators of the U1 endpoints.
type Deps struct {
	Users             access.UserStore
	Sessions          *access.Sessions
	Grants            access.Grants
	GrantAdmin        access.GrantAdmin
	Audit             *audit.Log
	Bindings          *binding.Service
	Identifiers       *identifier.Service  // Wave 2: Identifier_Mapping admin (A4)
	Search            *query.Service       // Wave 2: search orchestration (A1, A2)
	History           query.HistoryStore   // Wave 2: own Search_History (A3)
	Params            query.ParamsProvider // Wave 2: per-Project search parameters; nil -> proposed defaults
	ArgonParams       access.ArgonParams
	CookieSecure      bool
	SigninFailureWait time.Duration // signin_failure_delay (proposal; parameter)
}

// dummyHash is verified when the username is unknown, so response time does not reveal which usernames exist.
var dummyHash, _ = access.HashPassword("dummy-password-for-timing", access.ArgonParams{MemoryKiB: 8, Iterations: 1, Parallelism: 1})

type ctxKey string

const sessionKey ctxKey = "session"

// Mount registers the U1 endpoints on the server.
func (s *Server) Mount(d Deps) {
	v1 := s.Echo.Group("/api/v1")
	v1.POST("/session", d.signIn)

	authed := v1.Group("", d.requireSession)
	authed.GET("/session", d.currentSession)
	authed.DELETE("/session", d.signOut)
	authed.GET("/projects/:p/environments", d.environments)
	if d.Search != nil && d.History != nil {
		d.mountSearch(authed)
	}

	admin := authed.Group("/admin")
	admin.GET("/users", d.listUsers)
	admin.POST("/users", d.createUser)
	admin.PATCH("/users/:id", d.patchUser)
	admin.PUT("/projects/:p/grants", d.putGrant)
	admin.DELETE("/projects/:p/grants", d.deleteGrant)
	if d.Bindings != nil {
		d.mountBindings(admin)
	}
	if d.Identifiers != nil {
		d.mountIdentifiers(admin)
	}

	authed.GET("/audit", d.auditLog)
}

func errJSON(c echo.Context, status int, code, msg string) error {
	return c.JSON(status, ErrorEnvelope{Error: ErrorBody{Code: code, Message: msg}})
}

func denied(c echo.Context) error {
	return errJSON(c, http.StatusForbidden, "access_denied", "You do not have access to this.")
}

func (d Deps) record(ctx context.Context, e audit.Event) {
	if d.Audit != nil {
		_ = d.Audit.Record(ctx, e)
	}
}

func sess(c echo.Context) access.Session { return c.Get(string(sessionKey)).(access.Session) }

// requireSession authenticates from the cookie, extends the session and enforces CSRF on state-changing calls.
func (d Deps) requireSession(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ck, err := c.Cookie(cookieName)
		if err != nil || ck.Value == "" {
			return errJSON(c, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		}
		se, err := d.Sessions.Validate(c.Request().Context(), ck.Value)
		if err != nil {
			if errors.Is(err, access.ErrUnauthenticated) {
				return errJSON(c, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			}
			return err
		}
		switch c.Request().Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if err := access.CheckCSRF(se, c.Request().Header.Get("X-CSRF-Token")); err != nil {
				return errJSON(c, http.StatusForbidden, "csrf", "Missing or wrong CSRF token.")
			}
		}
		c.Set(string(sessionKey), se)
		return next(c)
	}
}

type signInReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type sessionResp struct {
	User      userResp             `json:"user"`
	Projects  []access.ProjectView `json:"projects"`
	CSRFToken string               `json:"csrf_token"`
	Admin     adminView            `json:"admin"`
}

// adminView tells the browser which admin links to show. It is a convenience only: every admin
// endpoint still authorizes the request itself (default deny).
type adminView struct {
	Access      bool `json:"access"`      // access_admin on any Project
	Audit       bool `json:"audit"`       // global pm or system_architect
	Identifiers bool `json:"identifiers"` // business_admin on any Project: Identifier_Mapping screen
}

type userResp struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

func (d Deps) signIn(c echo.Context) error {
	var req signInReq
	if err := c.Bind(&req); err != nil || req.Username == "" || req.Password == "" {
		return errJSON(c, http.StatusUnauthorized, "invalid_credentials", "Username or password is incorrect.")
	}
	ctx := c.Request().Context()
	u, err := d.Users.ByUsername(ctx, req.Username)
	hash := u.PasswordHash
	if errors.Is(err, access.ErrNoUser) {
		hash = dummyHash
	} else if err != nil {
		return err
	}
	ok, _ := access.VerifyPassword(req.Password, hash)
	if err != nil || !ok {
		who := ""
		if err == nil {
			who = u.ID
		}
		d.record(ctx, audit.Event{Actor: who, Action: "signin.failure", Detail: map[string]any{"known_account": err == nil}})
		time.Sleep(d.SigninFailureWait)
		return errJSON(c, http.StatusUnauthorized, "invalid_credentials", "Username or password is incorrect.")
	}
	if u.Disabled {
		d.record(ctx, audit.Event{Actor: u.ID, Action: "signin.disabled"})
		return errJSON(c, http.StatusForbidden, "account_disabled", "This account is disabled.")
	}
	se, err := d.Sessions.Create(ctx, u.ID)
	if err != nil {
		return err
	}
	_ = d.Users.MarkSignin(ctx, u.ID)
	d.record(ctx, audit.Event{Actor: u.ID, Action: "signin.success"})
	c.SetCookie(&http.Cookie{
		Name: cookieName, Value: se.ID, Path: "/", HttpOnly: true,
		Secure: d.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
	return d.writeSession(c, u.ID, u.Username, se.CSRF)
}

func (d Deps) writeSession(c echo.Context, id, username, csrf string) error {
	projects, err := d.GrantAdmin.ProjectsFor(c.Request().Context(), id)
	if err != nil {
		return err
	}
	if projects == nil {
		projects = []access.ProjectView{}
	}
	ctx := c.Request().Context()
	var adm adminView
	if adm.Access, err = d.Grants.HasAnyProjectRole(ctx, id, "access_admin"); err != nil {
		return err
	}
	if adm.Identifiers, err = d.Grants.HasAnyProjectRole(ctx, id, "business_admin"); err != nil {
		return err
	}
	pm, err := d.Grants.HasGlobalRole(ctx, id, "pm")
	if err != nil {
		return err
	}
	sa, err := d.Grants.HasGlobalRole(ctx, id, "system_architect")
	if err != nil {
		return err
	}
	adm.Audit = pm || sa
	return c.JSON(http.StatusOK, sessionResp{User: userResp{ID: id, Username: username}, Projects: projects, CSRFToken: csrf, Admin: adm})
}

func (d Deps) currentSession(c echo.Context) error {
	se := sess(c)
	// username is looked up through the user list to avoid a second store method for one field
	users, err := d.Users.List(c.Request().Context())
	if err != nil {
		return err
	}
	name := ""
	for _, u := range users {
		if u.ID == se.UserID {
			name = u.Username
		}
	}
	return d.writeSession(c, se.UserID, name, se.CSRF)
}

func (d Deps) signOut(c echo.Context) error {
	_ = d.Sessions.End(c.Request().Context(), sess(c).ID)
	c.SetCookie(&http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: d.CookieSecure, SameSite: http.SameSiteStrictMode})
	return c.NoContent(http.StatusNoContent)
}

func (d Deps) authorize(c echo.Context, a access.Action, project, env string) (bool, error) {
	err := access.Authorize(c.Request().Context(), d.Grants, sess(c).UserID, a, project, env)
	if errors.Is(err, access.ErrDenied) {
		d.record(c.Request().Context(), audit.Event{Actor: sess(c).UserID, Action: "access.denied",
			Project: project, Environment: env, Detail: map[string]any{"action": string(a)}})
		return false, nil
	}
	return err == nil, err
}

func (d Deps) environments(c echo.Context) error {
	p := c.Param("p")
	projects, err := d.GrantAdmin.ProjectsFor(c.Request().Context(), sess(c).UserID)
	if err != nil {
		return err
	}
	for _, pv := range projects {
		if pv.Code == p {
			return c.JSON(http.StatusOK, pv.Environments)
		}
	}
	d.record(c.Request().Context(), audit.Event{Actor: sess(c).UserID, Action: "access.denied", Project: p,
		Detail: map[string]any{"action": "environments.list"}})
	return denied(c) // no content and no counts (Req 3.4)
}

type adminUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Disabled bool   `json:"disabled"`
}

func (d Deps) listUsers(c echo.Context) error {
	if ok, err := d.authorize(c, access.ActAdminUsers, "", ""); err != nil || !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	us, err := d.Users.List(c.Request().Context())
	if err != nil {
		return err
	}
	out := make([]adminUser, 0, len(us))
	for _, u := range us {
		out = append(out, adminUser{u.ID, u.Username, u.Disabled})
	}
	return c.JSON(http.StatusOK, out)
}

type createUserReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

const minPasswordLen = 12

func (d Deps) createUser(c echo.Context) error {
	if ok, err := d.authorize(c, access.ActAdminUsers, "", ""); err != nil || !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	var req createUserReq
	if err := c.Bind(&req); err != nil || strings.TrimSpace(req.Username) == "" || len(req.Password) < minPasswordLen {
		return errJSON(c, http.StatusUnprocessableEntity, "invalid_input",
			"Username is required and the password needs at least 12 characters.")
	}
	h, err := access.HashPassword(req.Password, d.ArgonParams)
	if err != nil {
		return err
	}
	u, err := d.Users.Create(c.Request().Context(), strings.TrimSpace(req.Username), h)
	if errors.Is(err, access.ErrUserExists) {
		return errJSON(c, http.StatusConflict, "user_exists", "That username is already taken.")
	}
	if err != nil {
		return err
	}
	d.record(c.Request().Context(), audit.Event{Actor: sess(c).UserID, Action: "user.create",
		Detail: map[string]any{"user_id": u.ID}})
	return c.JSON(http.StatusCreated, adminUser{u.ID, u.Username, u.Disabled})
}

type patchUserReq struct {
	Disabled *bool `json:"disabled"`
}

func (d Deps) patchUser(c echo.Context) error {
	if ok, err := d.authorize(c, access.ActAdminUsers, "", ""); err != nil || !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	var req patchUserReq
	if err := c.Bind(&req); err != nil || req.Disabled == nil {
		return errJSON(c, http.StatusUnprocessableEntity, "invalid_input", "Send {\"disabled\": true|false}.")
	}
	id := c.Param("id")
	if err := d.Users.SetDisabled(c.Request().Context(), id, *req.Disabled); err != nil {
		if errors.Is(err, access.ErrNoUser) {
			return errJSON(c, http.StatusNotFound, "not_found", "Not found.")
		}
		return err
	}
	d.record(c.Request().Context(), audit.Event{Actor: sess(c).UserID, Action: "user.set_disabled",
		Detail: map[string]any{"user_id": id, "disabled": *req.Disabled}})
	return c.NoContent(http.StatusNoContent)
}

type grantReq struct {
	User        string `json:"user"`
	Environment string `json:"environment"`
	Kind        string `json:"kind"`
}

func (d Deps) grantCommon(c echo.Context) (grantReq, access.GrantKind, string, bool, error) {
	p := c.Param("p")
	if ok, err := d.authorize(c, access.ActAdminAccess, p, ""); err != nil || !ok {
		return grantReq{}, "", p, false, err
	}
	var req grantReq
	if err := c.Bind(&req); err != nil || req.User == "" || req.Environment == "" {
		return req, "", p, true, errJSON(c, http.StatusUnprocessableEntity, "invalid_input", "user, environment and kind are required.")
	}
	k := access.GrantKind(req.Kind)
	if k != access.GrantMembership && k != access.GrantUnmask {
		return req, "", p, true, errJSON(c, http.StatusUnprocessableEntity, "invalid_input", "kind must be membership or unmask.")
	}
	return req, k, p, true, nil
}

func (d Deps) putGrant(c echo.Context) error {
	req, kind, p, ok, err := d.grantCommon(c)
	if !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	if kind == "" {
		return nil // grantCommon already wrote the 422
	}
	if err := d.GrantAdmin.AddGrant(c.Request().Context(), kind, req.User, p, req.Environment, sess(c).UserID); err != nil {
		if errors.Is(err, access.ErrNoTarget) {
			return errJSON(c, http.StatusNotFound, "not_found", "Unknown user, Project or Environment.")
		}
		return err
	}
	d.record(c.Request().Context(), audit.Event{Actor: sess(c).UserID, Action: "grant.add", Project: p, Environment: req.Environment,
		Detail: map[string]any{"user_id": req.User, "kind": req.Kind}})
	return c.NoContent(http.StatusNoContent)
}

func (d Deps) deleteGrant(c echo.Context) error {
	req, kind, p, ok, err := d.grantCommon(c)
	if !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	if kind == "" {
		return nil
	}
	if err := d.GrantAdmin.RemoveGrant(c.Request().Context(), kind, req.User, p, req.Environment); err != nil {
		return err
	}
	d.record(c.Request().Context(), audit.Event{Actor: sess(c).UserID, Action: "grant.remove", Project: p, Environment: req.Environment,
		Detail: map[string]any{"user_id": req.User, "kind": req.Kind}})
	return c.NoContent(http.StatusNoContent)
}

type auditRow struct {
	Seq         int64          `json:"seq"`
	At          time.Time      `json:"at"`
	Actor       string         `json:"actor"`
	Action      string         `json:"action"`
	Project     string         `json:"project"`
	Environment string         `json:"environment"`
	Detail      map[string]any `json:"detail"`
}

func (d Deps) auditLog(c echo.Context) error {
	if ok, err := d.authorize(c, access.ActReadAudit, "", ""); err != nil || !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	rows, err := d.Audit.Rows(c.Request().Context())
	if err != nil {
		return err
	}
	out := make([]auditRow, 0, len(rows))
	for _, r := range rows {
		var det map[string]any
		_ = jsonUnmarshal(r.Detail, &det)
		out = append(out, auditRow{r.Seq, r.At, r.Actor, r.Action, r.Project, r.Environment, det})
	}
	return c.JSON(http.StatusOK, out)
}
