package query

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SourceBinding is the minimal view of a Source_Binding the renderer needs: the stream-selector
// labels that MUST appear in every rendered query. The query builder injects these server-side;
// they never come from user input (DD-04, Req 4.2). The binding guard (GuardSelectors) refuses any
// rendered query that is missing one of them (Req 4.3).
type SourceBinding struct {
	Selectors map[string]string
	// How to reach the Source, from the enabled Source_Binding. The secret is only a name (an
	// environment variable or a secret file), never a value (DD-20).
	Endpoint  string
	AuthType  string
	SecretRef string
}

// RenderedQuery is the output of a template: the stream-selector labels (echoed to the connector)
// and the final LogQL expression with every user value escaped.
type RenderedQuery struct {
	Selectors  map[string]string
	Expression string
}

// ErrBindingGuard is returned when a rendered query does not contain all of the binding's selectors.
// It is a structural safety net (Req 4.3): the renderer always injects the selectors, so this can
// only fire if a template is wrong — in which case the query must not run.
var ErrBindingGuard = errors.New("binding guard: rendered query is missing a binding selector")

// Template turns a validated Filter_Set into one Source query. Templates are code with typed inputs,
// never free query text (DD-04, Req 10.1): there is no path for a caller to supply LogQL.
type Template interface {
	Kind() string
	Render(fs FilterSet, b SourceBinding) (RenderedQuery, error)
}

// Registry maps a Source kind to its Template. Swapping the multi-value line-filter form (the exact
// shape is to be confirmed in the C.1 Loki spike, Step 3) is a change to the template only, so the
// rest of the search path is unaffected.
type Registry struct{ m map[string]Template }

// NewRegistry returns a registry with the built-in Loki template registered.
func NewRegistry() *Registry {
	r := &Registry{m: map[string]Template{}}
	r.Register(lokiTemplate{})
	return r
}

// DefaultRegistry is the registry the search Service uses when none is supplied.
func DefaultRegistry() *Registry { return NewRegistry() }

// Register adds or replaces a template (used to swap the line-filter form after the spike).
func (r *Registry) Register(t Template) { r.m[t.Kind()] = t }

// Render renders the Filter_Set for the given Source kind and then runs the binding guard, so a
// query that reaches the connector always carries the binding's selectors (Req 4.3).
func (r *Registry) Render(kind string, fs FilterSet, b SourceBinding) (RenderedQuery, error) {
	t, ok := r.m[kind]
	if !ok {
		return RenderedQuery{}, fmt.Errorf("no query template for source %q", kind)
	}
	rq, err := t.Render(fs, b)
	if err != nil {
		return RenderedQuery{}, err
	}
	if err := GuardSelectors(rq.Expression, b); err != nil {
		return RenderedQuery{}, err
	}
	return rq, nil
}

// lokiTemplate renders the Loki stream selector plus an escaped line filter (DD-04: selectors +
// escaped line filters, "parse in Finder"). It never concatenates raw user input into the query.
type lokiTemplate struct{}

func (lokiTemplate) Kind() string { return "loki" }

func (lokiTemplate) Render(fs FilterSet, b SourceBinding) (RenderedQuery, error) {
	var sb strings.Builder
	sb.WriteString(renderStreamSelector(b.Selectors))

	vals := identifierValues(fs)
	switch len(vals) {
	case 0:
		// Selector-only query (e.g. a pure time-window search). No user value to escape.
	case 1:
		// One value: an exact line-filter match on the escaped value.
		// NOTE: |= vs |~ and the single-vs-alternation form are TO BE CONFIRMED IN THE C.1 LOKI
		// SPIKE (Step 3). Kept behind this template so only this file changes when confirmed.
		sb.WriteString(` |= "`)
		sb.WriteString(lokiStringEscape(vals[0]))
		sb.WriteString(`"`)
	default:
		// Several values of one or more types (Req 6.2, multi-value): an escaped regex alternation.
		// Each value is regex-escaped (regexp.QuoteMeta) so no user metacharacter is interpreted,
		// then the whole regex is escaped for the double-quoted LogQL string literal.
		// NOTE: alternation vs one-query-per-value is TO BE CONFIRMED IN THE C.1 LOKI SPIKE (Step 3).
		sb.WriteString(` |~ "`)
		sb.WriteString(lokiStringEscape(regexAlternation(vals)))
		sb.WriteString(`"`)
	}
	return RenderedQuery{Selectors: cloneSelectors(b.Selectors), Expression: sb.String()}, nil
}

// identifierValues returns the non-blank identifier values of a Filter_Set, in order.
func identifierValues(fs FilterSet) []string {
	var out []string
	for _, id := range fs.Identifiers {
		if v := strings.TrimSpace(id.Value); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// renderStreamSelector builds the LogQL stream selector `{k1="v1", k2="v2"}` from the binding
// selectors, with keys sorted for a stable, testable string and every value escaped.
func renderStreamSelector(sel map[string]string) string {
	if len(sel) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(sel))
	for k := range sel {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+`="`+lokiStringEscape(sel[k])+`"`)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// regexAlternation builds `(?:v1|v2|...)` with each value regex-escaped.
func regexAlternation(vals []string) string {
	quoted := make([]string, len(vals))
	for i, v := range vals {
		quoted[i] = regexp.QuoteMeta(v)
	}
	return "(?:" + strings.Join(quoted, "|") + ")"
}

// lokiStringEscape escapes a string for a LogQL double-quoted string literal: backslash first, then
// the double quote. Backticks need no escaping inside a double-quoted literal, so a user value can
// never break out of the string (property P-f: no unescaped quote or backtick from user input).
func lokiStringEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// GuardSelectors refuses a rendered expression that is missing any of the binding's selectors. It is
// the single structural choke point for Req 4.3: a query without the binding selectors never runs.
func GuardSelectors(expr string, b SourceBinding) error {
	for k, v := range b.Selectors {
		if !strings.Contains(expr, k+`="`+lokiStringEscape(v)+`"`) {
			return ErrBindingGuard
		}
	}
	return nil
}

func cloneSelectors(sel map[string]string) map[string]string {
	if sel == nil {
		return nil
	}
	out := make(map[string]string, len(sel))
	for k, v := range sel {
		out[k] = v
	}
	return out
}
