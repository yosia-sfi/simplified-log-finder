package query

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseParamsMergesOntoDefaults(t *testing.T) {
	// A partial document overrides only the named fields; the rest keep their proposed defaults.
	p := ParseParams(json.RawMessage(`{"max_range":"2h","result_cap":10,"loki_direction":"forward"}`))
	if p.MaxRange != 2*time.Hour {
		t.Errorf("max_range = %v, want 2h", p.MaxRange)
	}
	if p.ResultCap != 10 {
		t.Errorf("result_cap = %d, want 10", p.ResultCap)
	}
	if p.LokiDirection != "forward" {
		t.Errorf("loki_direction = %q, want forward", p.LokiDirection)
	}
	// Untouched fields keep defaults.
	if p.ExactWindow != 5*time.Minute || p.ApproxWindow != 30*time.Minute {
		t.Errorf("windows = %v / %v, want 5m / 30m", p.ExactWindow, p.ApproxWindow)
	}
	// Empty and malformed documents degrade to the defaults rather than failing.
	if ParseParams(nil) != DefaultParams() || ParseParams(json.RawMessage(`not json`)) != DefaultParams() {
		t.Error("empty or malformed params should fall back to defaults")
	}
}

func TestParamsEffectiveMaxRangeNeverBeyondRetention(t *testing.T) {
	p := DefaultParams()
	p.MaxRange = 24 * time.Hour
	p.LokiRetention = 6 * time.Hour
	if p.effectiveMaxRange() != 6*time.Hour {
		t.Fatalf("effectiveMaxRange = %v, want 6h (capped by retention)", p.effectiveMaxRange())
	}
	p.LokiRetention = 0 // unknown
	if p.effectiveMaxRange() != 24*time.Hour {
		t.Fatalf("effectiveMaxRange = %v, want 24h when retention unknown", p.effectiveMaxRange())
	}
}

func TestResolveExactVsApproximateWindowWidths(t *testing.T) {
	at := "2026-11-20T15:00:33+07:00"
	p := DefaultParams()

	exact, _, err := Resolve(FilterSet{Time: TimeSpec{Kind: "exact", At: at}}, false, now, p)
	if err != nil {
		t.Fatal(err)
	}
	if exact.To.Sub(exact.From) != 2*p.ExactWindow {
		t.Fatalf("exact width = %v, want %v", exact.To.Sub(exact.From), 2*p.ExactWindow)
	}

	approx, _, err := Resolve(FilterSet{Time: TimeSpec{Kind: "approximate", At: at}}, false, now, p)
	if err != nil {
		t.Fatal(err)
	}
	if approx.To.Sub(approx.From) != 2*p.ApproxWindow {
		t.Fatalf("approx width = %v, want %v", approx.To.Sub(approx.From), 2*p.ApproxWindow)
	}
}

func TestValidateIdentifiersUnknownTypeAndBadFormat(t *testing.T) {
	vocab := NewVocabulary([]Mapping{{Type: "cif", ValueFormat: `^\d{10}$`}})

	// Unknown type is rejected against the vocabulary.
	if p := ValidateIdentifiers(FilterSet{Identifiers: []Identifier{{Type: "account", Value: "x"}}}, vocab); len(p) != 1 || p[0].Field != "identifiers" {
		t.Fatalf("unknown type: %+v", p)
	}
	// Known type, bad value.
	if p := ValidateIdentifiers(FilterSet{Identifiers: []Identifier{{Type: "cif", Value: "12"}}}, vocab); len(p) != 1 || p[0].Field != "identifiers.cif" {
		t.Fatalf("bad value: %+v", p)
	}
	// Known type, good value.
	if p := ValidateIdentifiers(FilterSet{Identifiers: []Identifier{{Type: "cif", Value: "1234567890"}}}, vocab); len(p) != 0 {
		t.Fatalf("good value should pass: %+v", p)
	}
	// An empty vocabulary skips enforcement at the handler level (Empty() is true).
	if !NewVocabulary(nil).Empty() {
		t.Fatal("nil mappings should produce an empty vocabulary")
	}
}
