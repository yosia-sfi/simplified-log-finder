// Package query holds the Filter_Set shape, the real manual-search logic (validation, WIB<->UTC
// conversion, Time_Window rules), the query template registry with its binding guard, and the
// search orchestration that turns a validated Filter_Set into a bounded, read-only call to a
// connector.Connector. The connector is still the fake in Step 2; the real Loki connector and the
// C.1 spike are Steps 3-4. Parsing and masking of log content are Wave 3.
package query

import (
	"errors"
	"strings"
	"time"
)

// TimeSpec is the time part of a Filter_Set (contract B). kind is one of exact, approximate, vague
// or none. From/To are an optional backend-tolerated explicit range (not part of the published
// contract B shape): when both are present they define the window directly and are checked against
// max_range. They let the frontend express "a window larger than Max_Range" for provider state 7
// without the backend having to infer a span from a single instant.
type TimeSpec struct {
	Kind       string `json:"kind"`
	At         string `json:"at,omitempty"`
	Expression string `json:"expression,omitempty"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
}

// Identifier is one value a search filters by (contract B). identifiers is a list (Req 12).
type Identifier struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// FilterSet is the shared Filter_Set object (contract B). Only the fields the search logic needs
// are typed; unknown keys are ignored on decode and the handler echoes the raw body verbatim.
type FilterSet struct {
	Time        TimeSpec     `json:"time"`
	Environment string       `json:"environment"`
	Identifiers []Identifier `json:"identifiers"`
}

// Window is a resolved, bounded search window in UTC.
type Window struct {
	From, To time.Time
}

// WIB renders the window in Western Indonesia Time (UTC+7) as ISO-8601 strings for the response.
func (w Window) WIB() (from, to string) {
	return ToWIB(w.From).Format(time.RFC3339), ToWIB(w.To).Format(time.RFC3339)
}

// Validation outcomes that map to specific HTTP errors in the handler.
var (
	ErrMissingFilters = errors.New("no identifier and no time window")
	ErrWindowRequired = errors.New("a time window is required")
	ErrConfirmNeeded  = errors.New("vague time not confirmed")
	ErrWindowTooLarge = errors.New("time window is larger than the maximum range")
)

// Resolve turns a Filter_Set into a bounded Window in UTC, or the reason it cannot, applying the
// Time_Window rules (design "Window rules", Req 7 & 9):
//
//   - exact        -> at ± exact_window
//   - approximate  -> at ± approx_window
//   - vague         -> 409 confirmation_required unless confirmed, then at ± approx_window
//   - none / absent -> 422 window_required (or missing_filters when there is no identifier either)
//   - any computed window wider than max_range (never beyond loki_retention) -> 422 window_too_large
//
// The input instants are WIB (the ISO strings carry +07:00); the returned Window is UTC, ready for
// the Source. When the error is ErrWindowTooLarge the returned int is max_range in hours
// (details.max_hours). No Source is ever called without a Window from here (property P-e).
func Resolve(fs FilterSet, confirmed bool, now time.Time, p Params) (Window, int, error) {
	maxRange := p.effectiveMaxRange()
	maxHours := int(maxRange.Hours())

	// An explicit from/to range wins when both ends parse. This is how an over-large window is
	// expressed without inferring a span from a single instant.
	if fs.Time.From != "" && fs.Time.To != "" {
		from, e1 := time.Parse(time.RFC3339, fs.Time.From)
		to, e2 := time.Parse(time.RFC3339, fs.Time.To)
		if e1 == nil && e2 == nil {
			if to.Sub(from) > maxRange {
				return Window{}, maxHours, ErrWindowTooLarge
			}
			return Window{From: from.UTC(), To: to.UTC()}, 0, nil
		}
	}

	switch fs.Time.Kind {
	case "exact":
		return boundedWindow(fs.Time.At, p.ExactWindow, maxRange, maxHours)
	case "approximate":
		return boundedWindow(fs.Time.At, p.ApproxWindow, maxRange, maxHours)
	case "vague":
		if !confirmed {
			// The proposal needs a full date-time in time.at; without one there is nothing to confirm.
			if _, ok := ProposeWindow(fs, p); !ok {
				return Window{}, 0, ErrWindowRequired
			}
			return Window{}, 0, ErrConfirmNeeded
		}
		return boundedWindow(fs.Time.At, p.ApproxWindow, maxRange, maxHours)
	default: // "none" or absent
		if !hasIdentifier(fs) {
			return Window{}, 0, ErrMissingFilters
		}
		return Window{}, 0, ErrWindowRequired
	}
}

// boundedWindow builds at ± pad in UTC and rejects a window wider than maxRange.
func boundedWindow(at string, pad, maxRange time.Duration, maxHours int) (Window, int, error) {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return Window{}, 0, ErrWindowRequired
	}
	w := Window{From: ToUTC(t.Add(-pad)), To: ToUTC(t.Add(pad))}
	if w.To.Sub(w.From) > maxRange {
		return Window{}, maxHours, ErrWindowTooLarge
	}
	return w, 0, nil
}

func hasIdentifier(fs FilterSet) bool {
	for _, id := range fs.Identifiers {
		if strings.TrimSpace(id.Value) != "" {
			return true
		}
	}
	return false
}

// FieldError names a Filter_Set field that failed validation (contract A1 details: field, expected).
type FieldError struct {
	Field    string
	Expected string
	Message  string
}

// Warning is a non-blocking note returned by validate (contract A1 warnings[]).
type Warning struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidateFilterSet checks the shape of a Filter_Set for the manual validate endpoint: a known
// time kind and, for exact/approximate, a present 'at'. Identifier values are checked separately
// against the Project vocabulary (ValidateIdentifiers). An empty result means the shape is
// acceptable; warnings are separate.
func ValidateFilterSet(fs FilterSet) []FieldError {
	var out []FieldError
	switch fs.Time.Kind {
	case "", "exact", "approximate", "vague", "none":
	default:
		out = append(out, FieldError{"time.kind", "exact|approximate|vague|none", "Unknown time kind."})
	}
	if (fs.Time.Kind == "exact" || fs.Time.Kind == "approximate") && strings.TrimSpace(fs.Time.At) == "" {
		out = append(out, FieldError{"time.at", "an ISO-8601 timestamp", "This time kind needs an 'at' value."})
	}
	for _, id := range fs.Identifiers {
		if strings.TrimSpace(id.Value) == "" {
			out = append(out, FieldError{"identifiers", "each identifier needs a non-empty value", "An identifier is missing its value."})
			break
		}
	}
	return out
}

// Warnings returns non-blocking notes for a Filter_Set.
func Warnings(fs FilterSet) []Warning {
	out := []Warning{}
	if fs.Time.Kind == "vague" {
		out = append(out, Warning{"time", "The time is vague and will need confirmation before a search runs."})
	}
	if (fs.Time.Kind == "none" || fs.Time.Kind == "") && len(fs.Identifiers) == 0 {
		out = append(out, Warning{"filter_set", "Add an identifier or a time window to search."})
	}
	return out
}
