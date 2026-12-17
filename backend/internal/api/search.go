package api

import (
	"encoding/json"
	"errors"
	"net/http"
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
	FilterSet json.RawMessage `json:"filter_set"`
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
	if ok, err := d.authorize(c, access.ActSearch, p, fs.Environment); err != nil || !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	if problems := query.ValidateFilterSet(fs); len(problems) > 0 {
		pr := problems[0]
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", pr.Message,
			map[string]any{"field": pr.Field, "expected": pr.Expected})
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

// runSearch runs a confirmed search (contract A2). Step 1 does minimal validation and reads lines
// from the injected connector through the query service; real window maths and Loki arrive in Step 2.
func (d Deps) runSearch(c echo.Context) error {
	p := c.Param("p")
	var req searchReq
	if err := c.Bind(&req); err != nil {
		return errJSON(c, http.StatusUnprocessableEntity, "invalid_filter", "Request body is not valid.")
	}
	// Access first, so a denial leaks nothing about filters or windows (Req 3.4).
	if ok, err := d.authorize(c, access.ActSearch, p, req.Environment); err != nil || !ok {
		if err != nil {
			return err
		}
		return denied(c)
	}
	if req.Mode != "manual" && req.Mode != "natural_language" {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", "mode must be manual or natural_language.",
			map[string]any{"field": "mode", "expected": "manual|natural_language"})
	}
	var fs query.FilterSet
	if len(req.FilterSet) == 0 || json.Unmarshal(req.FilterSet, &fs) != nil {
		return errDetails(c, http.StatusUnprocessableEntity, "invalid_filter", "filter_set is not a valid object.",
			map[string]any{"field": "filter_set", "expected": "a Filter_Set object"})
	}
	if req.Environment == "" {
		req.Environment = fs.Environment
	}

	w, maxHours, err := query.Resolve(fs, req.Confirmed, time.Now())
	if err != nil {
		return d.searchResolveError(c, p, err, maxHours)
	}

	out, err := d.Search.Search(c.Request().Context(), w, fs)
	if err != nil {
		if errors.Is(err, query.ErrSourceBusy) {
			return errJSON(c, http.StatusTooManyRequests, "source_busy", "Too many searches at once. Please try again shortly.")
		}
		return err
	}

	rec, err := d.History.Add(c.Request().Context(), sess(c).UserID, p, req.Environment, req.Mode, req.FilterSet)
	if err != nil {
		return err
	}
	d.record(c.Request().Context(), audit.Event{Actor: sess(c).UserID, Action: "search.run", Project: p, Environment: req.Environment,
		Detail: map[string]any{"search_id": rec.ID, "mode": req.Mode, "line_count": len(out.Lines),
			"nothing_found": out.NothingFound, "partial": out.Partial}})

	return c.JSON(http.StatusOK, buildSearchResp(rec.ID, w, out))
}

// searchResolveError maps a window resolution failure to its HTTP error (contract A2).
func (d Deps) searchResolveError(c echo.Context, p string, err error, maxHours int) error {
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
		return errJSON(c, http.StatusConflict, "confirmation_required", "The time is vague. Please confirm the window before searching.")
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
