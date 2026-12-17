package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/access"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/query"
)

// mountSearch registers the Wave 2 search endpoints (contract A1-A3). filters/validate and searches
// are POST (CSRF enforced by requireSession); history is a read.
func (d Deps) mountSearch(authed *echo.Group) {
	authed.POST("/projects/:p/filters/validate", d.validateFilters)
	authed.POST("/projects/:p/searches", d.runSearch)
	authed.GET("/projects/:p/searches/history", d.searchHistory)
}

// errDetails writes the error envelope with a details object.
func errDetails(c echo.Context, status int, code, msg string, details map[string]any) error {
	return c.JSON(status, ErrorEnvelope{Error: ErrorBody{Code: code, Message: msg, Details: details}})
}

type validateReq struct {
	Environment string          `json:"environment"` // optional: validation never touches a Source
	FilterSet   json.RawMessage `json:"filter_set"`
}

// validateFilters validates a manual Filter_Set without touching a Source (contract A1).
func (d Deps) validateFilters(c echo.Context) error {
	p := c.Param("p")
	var req validateReq
	if err := c.Bind(&req); err != nil || len(req.FilterSet) == 0 {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", "A filter_set is required.",
			map[string]any{"field": "filter_set", "expected": "a Filter_Set object"})
	}
	var fs query.FilterSet
	if err := json.Unmarshal(req.FilterSet, &fs); err != nil {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", "filter_set is not a valid object.",
			map[string]any{"field": "filter_set", "expected": "a Filter_Set object"})
	}
	// The Environment is optional on validate because it never touches a Source. When one is named,
	// at the top level or inside filter_set, the two must agree and the caller needs membership of
	// it. When none is named, membership of any Environment of the Project is enough. The frontend
	// sends the Filter_Set alone (contract A1), so validate must not demand an Environment (N-047).
	env, ferr := reconcileEnv(req.Environment, fs.Environment)
	if ferr != nil {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", ferr.Message,
			map[string]any{"field": ferr.Field, "expected": ferr.Expected})
	}
	var allowed bool
	var aerr error
	if env != "" {
		allowed, aerr = d.authorize(c, access.ActSearch, p, env)
	} else {
		allowed, aerr = d.authorizeAnyEnvironment(c, p, "filters.validate")
	}
	if aerr != nil {
		return aerr
	}
	if !allowed {
		return denied(c)
	}
	if problems := query.ValidateFilterSet(fs); len(problems) > 0 {
		pr := problems[0]
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", pr.Message,
			map[string]any{"field": pr.Field, "expected": pr.Expected})
	}
	// Validate identifier values against the Project vocabulary and each type's value_format. This
	// is the same validator the search path and the future NL path use (property P-d). It is only
	// applied once a Project has configured Identifier_Mapping types, so onboarding order does not
	// change the contract for Projects with none yet.
	if vocab := d.vocabulary(c.Request().Context(), p); !vocab.Empty() {
		if problems := query.ValidateIdentifiers(fs, vocab); len(problems) > 0 {
			pr := problems[0]
			return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", pr.Message,
				map[string]any{"field": pr.Field, "expected": pr.Expected})
		}
	}
	return c.JSON(http.StatusOK, map[string]any{
		"filter_set": req.FilterSet,
		"warnings":   query.Warnings(fs),
	})
}

type searchReq struct {
	Environment string          `json:"environment"`
	Mode        string          `json:"mode"`
	FilterSet   json.RawMessage `json:"filter_set"`
	Confirmed   bool            `json:"confirmed"`
}

type windowWIB struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type sourceView struct {
	Name    string  `json:"name"`
	OK      bool    `json:"ok"`
	Message *string `json:"message"`
}

type lineView struct {
	TS     string `json:"ts"`
	Source string `json:"source"`
	Line   string `json:"line"`
}

type searchResp struct {
	SearchID      string       `json:"search_id"`
	WindowWIB     windowWIB    `json:"window_wib"`
	Sources       []sourceView `json:"sources"`
	Lines         []lineView   `json:"lines"`
	MoreAvailable bool         `json:"more_available"`
	Partial       bool         `json:"partial"`
	NothingFound  bool         `json:"nothing_found"`
}

var wibZone = time.FixedZone("WIB", 7*3600)

// runSearch runs a confirmed search (contract A2). It reconciles the environment, validates the
// Filter_Set, resolves the Time_Window, renders a binding-guarded query and runs it against the
// (fake for now) connector, then assembles the response and records the search to history.
func (d Deps) runSearch(c echo.Context) error {
	ctx := c.Request().Context()
	p := c.Param("p")
	var req searchReq
	if err := c.Bind(&req); err != nil {
		return errJSON(c, http.StatusUnprocessableEntity, "invalid_filter", "Request body is not valid.")
	}
	var fs query.FilterSet
	if len(req.FilterSet) == 0 || json.Unmarshal(req.FilterSet, &fs) != nil {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", "filter_set is not a valid object.",
			map[string]any{"field": "filter_set", "expected": "a Filter_Set object"})
	}
	// Environment reconciliation (Step 2 decision 1, closing Step 1 review finding #1): the
	// request environment and filter_set.environment must name the same Environment. The request is
	// authorized and the Source queried against that single value, so there is no cross-environment
	// gap between the authorized Environment and the queried one.
	env, ferr := reconcileEnv(req.Environment, fs.Environment)
	if ferr != nil {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", ferr.Message,
			map[string]any{"field": ferr.Field, "expected": ferr.Expected})
	}
	req.Environment, fs.Environment = env, env

	// Access first on the queried Environment, so a denial leaks nothing about filters or windows (Req 3.4).
	if ok, err := d.authorize(c, access.ActSearch, p, env); err != nil || !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	if req.Mode != "manual" && req.Mode != "natural_language" {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", "mode must be manual or natural_language.",
			map[string]any{"field": "mode", "expected": "manual|natural_language"})
	}
	// Validate identifier values against the Project vocabulary (same validator as validate / NL, P-d).
	if vocab := d.vocabulary(ctx, p); !vocab.Empty() {
		if problems := query.ValidateIdentifiers(fs, vocab); len(problems) > 0 {
			pr := problems[0]
			return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", pr.Message,
				map[string]any{"field": pr.Field, "expected": pr.Expected})
		}
	}

	params := d.paramsFor(ctx, p)
	w, maxHours, err := query.Resolve(fs, req.Confirmed, time.Now(), params)
	if err != nil {
		return d.searchResolveError(c, p, err, maxHours, fs, params)
	}

	b := d.bindingFor(ctx, p, env)
	out, err := d.Search.Search(ctx, w, fs, b, params)
	if err != nil {
		if errors.Is(err, query.ErrSourceBusy) {
			return errJSON(c, http.StatusTooManyRequests, "source_busy", "Too many searches at once. Please try again shortly.")
		}
		if errors.Is(err, query.ErrBindingGuard) {
			// The query is missing the binding's selectors: refuse and audit, never run it (Req 4.3).
			d.record(ctx, audit.Event{Actor: sess(c).UserID, Action: "search.binding_guard_refused",
				Project: p, Environment: env, Detail: map[string]any{"reason": "missing binding selectors"}})
			return errJSON(c, http.StatusInternalServerError, "source_error", "The search could not be run.")
		}
		return err
	}

	rec, err := d.History.Add(ctx, sess(c).UserID, p, env, req.Mode, req.FilterSet)
	if err != nil {
		return err
	}
	d.record(ctx, audit.Event{Actor: sess(c).UserID, Action: "search.run", Project: p, Environment: env,
		Detail: map[string]any{"search_id": rec.ID, "mode": req.Mode, "line_count": len(out.Lines),
			"nothing_found": out.NothingFound, "partial": out.Partial}})

	return c.JSON(http.StatusOK, buildSearchResp(rec.ID, w, out))
}

// reconcileEnv returns the single Environment to authorize and query, or a FieldError when the
// request environment and filter_set.environment are both present and disagree (Step 2 decision 1).
func reconcileEnv(reqEnv, fsEnv string) (string, *query.FieldError) {
	reqEnv, fsEnv = strings.TrimSpace(reqEnv), strings.TrimSpace(fsEnv)
	if reqEnv != "" && fsEnv != "" && reqEnv != fsEnv {
		return "", &query.FieldError{
			Field:    "environment",
			Expected: "request.environment and filter_set.environment must name the same Environment",
			Message:  fmt.Sprintf("Environment mismatch: request says %q but the filter_set says %q.", reqEnv, fsEnv),
		}
	}
	if reqEnv != "" {
		return reqEnv, nil
	}
	return fsEnv, nil
}

// paramsFor returns the per-Project search parameters, or the proposed defaults when no provider is
// wired (the laptop phase or tests).
func (d Deps) paramsFor(ctx context.Context, project string) query.Params {
	if d.Params != nil {
		return d.Params.ParamsFor(ctx, project)
	}
	return query.DefaultParams()
}

// vocabulary builds the identifier-type vocabulary from the Project's Identifier_Mapping rows. A
// Project with no mappings yet yields an empty vocabulary, which the handlers treat as "skip
// identifier-value validation" so onboarding order does not change the contract.
func (d Deps) vocabulary(ctx context.Context, project string) query.Vocabulary {
	if d.Identifiers == nil {
		return query.NewVocabulary(nil)
	}
	ids, err := d.Identifiers.List(ctx, project)
	if err != nil {
		return query.NewVocabulary(nil)
	}
	ms := make([]query.Mapping, 0, len(ids))
	for _, i := range ids {
		ms = append(ms, query.Mapping{Type: i.Type, ValueFormat: i.ValueFormat})
	}
	return query.NewVocabulary(ms)
}

// bindingFor returns the enabled Loki Source_Binding's selectors for the Environment, which the
// renderer injects into every query and the binding guard enforces (Req 4.2-4.3). When no binding
// service is wired or no enabled Loki binding exists, the selectors are empty; the fake connector
// ignores them in Step 2 and the real connector requires them in Step 3.
func (d Deps) bindingFor(ctx context.Context, project, env string) query.SourceBinding {
	if d.Bindings == nil {
		return query.SourceBinding{}
	}
	list, err := d.Bindings.List(ctx, project)
	if err != nil {
		return query.SourceBinding{}
	}
	for _, b := range list {
		if b.Enabled && b.Kind == "loki" && b.Environment == env {
			var sel map[string]string
			if len(b.Selectors) > 0 {
				_ = json.Unmarshal(b.Selectors, &sel)
			}
			return query.SourceBinding{Selectors: sel, Endpoint: b.Endpoint, AuthType: b.AuthType, SecretRef: b.SecretRef}
		}
	}
	return query.SourceBinding{}
}

// searchResolveError maps a window resolution failure to its HTTP error (contract A2).
func (d Deps) searchResolveError(c echo.Context, p string, err error, maxHours int, fs query.FilterSet, params query.Params) error {
	switch {
	case errors.Is(err, query.ErrMissingFilters):
		hist, _ := d.History.List(c.Request().Context(), sess(c).UserID, p)
		offer := make([]map[string]any, 0, len(hist))
		for _, r := range hist {
			offer = append(offer, map[string]any{"search_id": r.ID, "at": r.At})
		}
		return errDetails(c, http.StatusUnprocessableEntity, "missing_filters",
			"Add an identifier or a time window to search.", map[string]any{"history": offer})
	case errors.Is(err, query.ErrConfirmNeeded):
		details := map[string]any{}
		if prop, ok := query.ProposeWindow(fs, params); ok {
			from, to := prop.Window.WIB()
			details["window_wib"] = map[string]any{"from": from, "to": to}
			details["assumed_date"] = prop.AssumedDate
		}
		return errDetails(c, http.StatusConflict, "confirmation_required",
			"The time is vague. Please confirm the window before searching.", details)
	case errors.Is(err, query.ErrWindowRequired):
		return errJSON(c, http.StatusUnprocessableEntity, "window_required", "A time window is required.")
	case errors.Is(err, query.ErrWindowTooLarge):
		return errDetails(c, http.StatusUnprocessableEntity, "window_too_large",
			"The time window is larger than the maximum range.", map[string]any{"max_hours": maxHours})
	default:
		return err
	}
}

func buildSearchResp(searchID string, w query.Window, out query.Outcome) searchResp {
	from, to := w.WIB()
	sources := make([]sourceView, 0, len(out.Sources))
	for _, s := range out.Sources {
		sources = append(sources, sourceView{Name: s.Name, OK: s.OK, Message: s.Message})
	}
	lines := make([]lineView, 0, len(out.Lines))
	for _, l := range out.Lines {
		lines = append(lines, lineView{TS: l.Time.In(wibZone).Format(time.RFC3339), Source: l.Source, Line: l.Raw})
	}
	return searchResp{
		SearchID:      searchID,
		WindowWIB:     windowWIB{From: from, To: to},
		Sources:       sources,
		Lines:         lines,
		MoreAvailable: out.MoreAvailable,
		Partial:       out.Partial,
		NothingFound:  out.NothingFound,
	}
}

type historyView struct {
	SearchID        string          `json:"search_id"`
	FilterSetMasked json.RawMessage `json:"filter_set_masked"`
	At              time.Time       `json:"at"`
}

// searchHistory returns the signed-in user's own searches, newest first (contract A3).
func (d Deps) searchHistory(c echo.Context) error {
	p := c.Param("p")
	uid := sess(c).UserID
	projects, err := d.GrantAdmin.ProjectsFor(c.Request().Context(), uid)
	if err != nil {
		return err
	}
	allowed := false
	for _, pv := range projects {
		if pv.Code == p {
			allowed = true
			break
		}
	}
	if !allowed {
		d.record(c.Request().Context(), audit.Event{Actor: uid, Action: "access.denied", Project: p,
			Detail: map[string]any{"action": "searches.history"}})
		return denied(c)
	}
	recs, err := d.History.List(c.Request().Context(), uid, p)
	if err != nil {
		return err
	}
	out := make([]historyView, 0, len(recs))
	for _, r := range recs {
		out = append(out, historyView{SearchID: r.ID, FilterSetMasked: r.FilterSet, At: r.At})
	}
	return c.JSON(http.StatusOK, out)
}
