// Package query holds the Filter_Set shape and the search orchestration that turns a validated
// Filter_Set into a bounded, read-only call to a connector.Connector. Step 1 keeps the window
// maths deliberately small (an exact time becomes a short window; a vague time needs confirmation;
// an over-large explicit range is rejected). Real WIB conversion, Loki templates and the binding
// guard arrive in Step 2.
package query

import (
	"errors"
	"strings"
	"time"
)

// TimeSpec is the time part of a Filter_Set (contract B). kind is one of exact, approximate, vague
// or none. From/To are an optional backend-tolerated explicit range (not part of the published
// contract B shape): when both are present they define the window directly and are checked against
// the maximum range. They let the frontend express "a window larger than Max_Range" for provider
// state 7 without the backend having to infer a span from a single instant.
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

// FilterSet is the shared Filter_Set object (contract B). Only the fields the Step 1 logic needs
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

var wib = time.FixedZone("WIB", 7*3600)

// WIB renders the window in Western Indonesia Time (UTC+7) as ISO-8601 strings for the response.
func (w Window) WIB() (from, to string) {
	return w.From.In(wib).Format(time.RFC3339), w.To.In(wib).Format(time.RFC3339)
}

// Resolution parameters. MaxWindowHours is the Step 1 stand-in for the per-Project Max_Range.
const (
	MaxWindowHours = 24
	exactPad       = 5 * time.Minute
)

// Validation outcomes that map to specific HTTP errors in the handler.
var (
	ErrMissingFilters = errors.New("no identifier and no time window")
	ErrWindowRequired = errors.New("a time window is required")
	ErrConfirmNeeded  = errors.New("vague time not confirmed")
	ErrWindowTooLarge = errors.New("time window is larger than the maximum range")
)

// Resolve turns a Filter_Set into a bounded Window or the reason it cannot. When the error is
// ErrWindowTooLarge the returned int is the maximum range in hours (for details.max_hours).
func Resolve(fs FilterSet, confirmed bool, now time.Time) (Window, int, error) {
	hasID := false
	for _, id := range fs.Identifiers {
		if strings.TrimSpace(id.Value) != "" {
			hasID = true
			break
		}
	}

	// An explicit range wins when both ends parse. This is how an over-large window is expressed.
	if fs.Time.From != "" && fs.Time.To != "" {
		from, e1 := time.Parse(time.RFC3339, fs.Time.From)
		to, e2 := time.Parse(time.RFC3339, fs.Time.To)
		if e1 == nil && e2 == nil {
			if to.Sub(from) > MaxWindowHours*time.Hour {
				return Window{}, MaxWindowHours, ErrWindowTooLarge
			}
			return Window{From: from.UTC(), To: to.UTC()}, 0, nil
		}
	}

	switch fs.Time.Kind {
	case "exact", "approximate":
		at, err := time.Parse(time.RFC3339, fs.Time.At)
		if err != nil {
			return Window{}, 0, ErrWindowRequired
		}
		return Window{From: at.Add(-exactPad).UTC(), To: at.Add(exactPad).UTC()}, 0, nil
	case "vague":
		if !confirmed {
			return Window{}, 0, ErrConfirmNeeded
		}
		at, err := time.Parse(time.RFC3339, fs.Time.At)
		if err != nil {
			return Window{}, 0, ErrWindowRequired
		}
		return Window{From: at.Add(-exactPad).UTC(), To: at.Add(exactPad).UTC()}, 0, nil
	default: // "none" or absent
		if !hasID {
			return Window{}, 0, ErrMissingFilters
		}
		return Window{}, 0, ErrWindowRequired
	}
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

// ValidateFilterSet checks a Filter_Set for the manual validate endpoint. It returns the blocking
// problems; an empty result means the set is acceptable (warnings are separate).
func ValidateFilterSet(fs FilterSet) []FieldError {
	var out []FieldError
	switch fs.Time.Kind {
	case "", "exact", "approximate", "vague", "none":
	default:
		out = append(out, FieldError{"time.kind", "exact|approximate|vague|none", "Unknown time kind."})
	}
	for _, id := range fs.Identifiers {
		if strings.TrimSpace(id.Value) == "" {
			out = append(out, FieldError{"identifiers", "each identifier needs a non-empty value", "An identifier is missing its value."})
			break
		}
	}
	if (fs.Time.Kind == "exact" || fs.Time.Kind == "approximate") && strings.TrimSpace(fs.Time.At) == "" {
		out = append(out, FieldError{"time.at", "an ISO-8601 timestamp", "This time kind needs an 'at' value."})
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
