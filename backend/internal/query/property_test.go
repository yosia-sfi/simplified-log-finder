package query

// Property tests for the Step 2 (C.2) correctness properties from design.md's "Correctness
// Properties" table. P-a (time conversion), P-d (Filter_Set validation), P-e (no Source call
// without a confirmed bounded window), P-f (query rendering: binding selectors injected, user
// values only escaped). P-b and P-c are Wave 3 (masking and parsing) and out of scope here.
//
// Run with at least 100 iterations per property, e.g. `go test -rapid.checks=1000 ./internal/query`.
// rapid's default is already 100 checks; the verification note records the count used.

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/connector"
)

// asciiValue is the alphabet for generated identifier values: letters and digits plus the regex
// metacharacters, the double quote, the backslash and the backtick, so escaping is stressed.
var asciiValue = rapid.RuneFrom([]rune{
	'a', 'b', 'c', 'd', 'e', 'A', 'B', 'C', '0', '1', '2', '9',
	'.', '*', '+', '?', '(', ')', '|', '[', ']', '{', '}', '^', '$', '\\', '"', '`', '-', '_', ' ',
})

// labelChar is the alphabet for binding selector values: plain lowercase alphanumerics, so no
// escaping is needed and the rendered selector is easy to assert on.
var labelChar = rapid.RuneFrom([]rune("abcdefghijklmnopqrstuvwxyz0123456789"))

// --- P-a: WIB <-> UTC conversion ------------------------------------------------------------

func TestPropertyWIBConversionRoundTripsAndShifts7h(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		y := rapid.IntRange(2000, 2100).Draw(t, "year")
		mo := rapid.IntRange(1, 12).Draw(t, "month")
		d := rapid.IntRange(1, 28).Draw(t, "day")
		h := rapid.IntRange(0, 23).Draw(t, "hour")
		mi := rapid.IntRange(0, 59).Draw(t, "min")
		s := rapid.IntRange(0, 59).Draw(t, "sec")
		ns := rapid.IntRange(0, 999999999).Draw(t, "nsec")

		twib := time.Date(y, time.Month(mo), d, h, mi, s, ns, wib)
		u := ToUTC(twib)

		// toWIB(toUTC(t)) == t : same instant and same WIB wall-clock fields.
		back := ToWIB(u)
		if !back.Equal(twib) {
			t.Fatalf("round-trip instant: %v != %v", back, twib)
		}
		if back.Year() != twib.Year() || back.Month() != twib.Month() || back.Day() != twib.Day() ||
			back.Hour() != twib.Hour() || back.Minute() != twib.Minute() || back.Second() != twib.Second() ||
			back.Nanosecond() != twib.Nanosecond() {
			t.Fatalf("round-trip wall clock: %v != %v", back, twib)
		}

		// toUTC(t) == t - 7h : the UTC wall-clock fields are 7 hours behind the WIB fields.
		wantWall := time.Date(twib.Year(), twib.Month(), twib.Day(), twib.Hour(), twib.Minute(),
			twib.Second(), twib.Nanosecond(), time.UTC).Add(-7 * time.Hour)
		gotWall := time.Date(u.Year(), u.Month(), u.Day(), u.Hour(), u.Minute(),
			u.Second(), u.Nanosecond(), time.UTC)
		if !gotWall.Equal(wantWall) {
			t.Fatalf("toUTC wall clock = %v, want %v", gotWall, wantWall)
		}
	})
}

// --- P-d: Filter_Set validation -------------------------------------------------------------

func TestPropertyValidatorVerdictMatchesVocabulary(t *testing.T) {
	patterns := []string{"", `^\d{10}$`, `^[A-Z]{3}$`, `^[a-fA-F0-9]{1,8}$`}
	rapid.Check(t, func(t *rapid.T) {
		nTypes := rapid.IntRange(1, 4).Draw(t, "nTypes")
		var mappings []Mapping
		var knownTypes []string
		for i := 0; i < nTypes; i++ {
			typ := fmt.Sprintf("t%d", i)
			knownTypes = append(knownTypes, typ)
			mappings = append(mappings, Mapping{Type: typ, ValueFormat: rapid.SampledFrom(patterns).Draw(t, "pat")})
		}
		vocab := NewVocabulary(mappings)

		drawTypes := append(append([]string{}, knownTypes...), "unknown", "")
		var fs FilterSet
		nIDs := rapid.IntRange(0, 5).Draw(t, "nIDs")
		for i := 0; i < nIDs; i++ {
			fs.Identifiers = append(fs.Identifiers, Identifier{
				Type:  rapid.SampledFrom(drawTypes).Draw(t, "type"),
				Value: rapid.StringOfN(asciiValue, 0, 6, -1).Draw(t, "value"),
			})
		}

		// Oracle: valid means no identifier is blank, of an unknown type, or outside its pattern.
		oracleValid := true
		for _, id := range fs.Identifiers {
			v := strings.TrimSpace(id.Value)
			m, known := lookupMapping(mappings, id.Type)
			if v == "" || !known {
				oracleValid = false
				break
			}
			if m.ValueFormat != "" && !regexp.MustCompile(m.ValueFormat).MatchString(v) {
				oracleValid = false
				break
			}
		}

		problems := ValidateIdentifiers(fs, vocab)
		if (len(problems) == 0) != oracleValid {
			t.Fatalf("verdict mismatch: validator ok=%v, oracle ok=%v, ids=%+v", len(problems) == 0, oracleValid, fs.Identifiers)
		}
		// The same function serves the manual and NL paths, so a second call (as if from NL) agrees.
		if len(ValidateIdentifiers(fs, vocab)) != len(problems) {
			t.Fatalf("validator is not deterministic across calls")
		}
	})
}

func lookupMapping(ms []Mapping, typ string) (Mapping, bool) {
	for _, m := range ms {
		if m.Type == typ {
			return m, true
		}
	}
	return Mapping{}, false
}

// --- P-e: no Source call without a confirmed, bounded window --------------------------------

func TestPropertyNoWindowWithoutConfirmationAndWithinMaxRange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		p := DefaultParams()
		p.MaxRange = time.Duration(rapid.IntRange(1, 48).Draw(t, "maxHours")) * time.Hour

		fs := FilterSet{Environment: "uat"}
		fs.Time.Kind = rapid.SampledFrom([]string{"exact", "approximate", "vague", "none", ""}).Draw(t, "kind")
		fs.Time.At = genWIBString(t, "at")
		if rapid.Bool().Draw(t, "hasID") {
			fs.Identifiers = []Identifier{{Type: "cif", Value: "123"}}
		}
		if rapid.Bool().Draw(t, "explicitRange") {
			from := genWIBTime(t, "from")
			span := time.Duration(rapid.IntRange(0, 72).Draw(t, "spanHours")) * time.Hour
			fs.Time.From = from.Format(time.RFC3339)
			fs.Time.To = from.Add(span).Format(time.RFC3339)
		}
		confirmed := rapid.Bool().Draw(t, "confirmed")

		w, _, err := Resolve(fs, confirmed, now, p)
		if err != nil {
			return // no window resolved => the handler makes no Source call
		}
		// A window was resolved, so a Source call may follow. It must be confirmed and bounded.
		if fs.Time.From == "" && fs.Time.Kind == "vague" && !confirmed {
			t.Fatalf("vague-unconfirmed resolved to a window")
		}
		if got := w.To.Sub(w.From); got > p.effectiveMaxRange() {
			t.Fatalf("window %v exceeds max_range %v", got, p.effectiveMaxRange())
		}
		// The bounded window runs cleanly against the Source (smoke; the fake never errors here).
		svc := NewService(&connector.Fake{}, DefaultCap)
		if _, e := svc.Search(context.Background(), w, fs, SourceBinding{}, p); e != nil {
			t.Fatalf("search with resolved window: %v", e)
		}
	})
}

// --- P-f: query rendering injects selectors and only escapes user values -------------------

func TestPropertyRenderInjectsSelectorsAndEscapesValues(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		b := genBinding(t)
		var fs FilterSet
		fs.Environment = "uat"
		nVals := rapid.IntRange(0, 4).Draw(t, "nVals")
		var vals []string
		for i := 0; i < nVals; i++ {
			// The renderer trims each value, so compare against the trimmed form and keep it
			// non-blank so it is actually rendered (identifierValues drops blank values).
			v := strings.TrimSpace(rapid.StringOfN(asciiValue, 1, 8, -1).Draw(t, fmt.Sprintf("v%d", i)))
			if v == "" {
				v = "x"
			}
			vals = append(vals, v)
			fs.Identifiers = append(fs.Identifiers, Identifier{Type: "cif", Value: v})
		}

		rq, err := DefaultRegistry().Render("loki", fs, b)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		expr := rq.Expression

		// 1. Every binding selector is present (clause 1 of P-f, Req 4.2/4.3).
		for k, sv := range b.Selectors {
			want := k + `="` + lokiStringEscape(sv) + `"`
			if !strings.Contains(expr, want) {
				t.Fatalf("selector %q missing in %q", want, expr)
			}
		}

		// 2. The expression parses into balanced string literals: a stray unescaped quote or
		//    backslash from a user value would break parsing or change the literal set (clause 2).
		lits, ok := extractStringLiterals(expr)
		if !ok {
			t.Fatalf("expression has an unbalanced/invalid string literal: %q", expr)
		}
		var want []string
		for _, k := range sortedKeys(b.Selectors) {
			want = append(want, b.Selectors[k])
		}
		switch len(vals) {
		case 0:
			// selector-only: no line filter literal
		case 1:
			want = append(want, vals[0]) // |= literal resolves back to the raw value
		default:
			want = append(want, regexAlternation(vals)) // |~ literal resolves to the regex source
		}
		if !equalSlices(lits, want) {
			t.Fatalf("literals = %#v, want %#v (expr %q)", lits, want, expr)
		}

		// 3. For the regex (multi-value) form, every value is regex-escaped and matched.
		if len(vals) >= 2 {
			src := regexAlternation(vals)
			re := regexp.MustCompile(src)
			for _, v := range vals {
				if !strings.Contains(src, regexp.QuoteMeta(v)) {
					t.Fatalf("value %q not regex-escaped in %q", v, src)
				}
				if !re.MatchString(v) {
					t.Fatalf("alternation does not match its own value %q", v)
				}
			}
		}
	})
}

func TestGuardSelectorsRefusesMissingSelector(t *testing.T) {
	b := SourceBinding{Selectors: map[string]string{"app": "demo", "env": "uat"}}
	if err := GuardSelectors(`{app="demo"} |= "x"`, b); err != ErrBindingGuard {
		t.Fatalf("want ErrBindingGuard for a missing selector, got %v", err)
	}
	if err := GuardSelectors(`{app="demo", env="uat"} |= "x"`, b); err != nil {
		t.Fatalf("want nil for a complete selector set, got %v", err)
	}
	// Render always injects every selector, so it never trips the guard.
	if _, err := DefaultRegistry().Render("loki", FilterSet{Identifiers: []Identifier{{Type: "cif", Value: "1"}}}, b); err != nil {
		t.Fatalf("render with full selectors: %v", err)
	}
}

// --- test helpers ---------------------------------------------------------------------------

func genBinding(t *rapid.T) SourceBinding {
	n := rapid.IntRange(0, 3).Draw(t, "nSelectors")
	sel := map[string]string{}
	for i := 0; i < n; i++ {
		k := fmt.Sprintf("label%d", i)
		sel[k] = "v" + rapid.StringOfN(labelChar, 1, 5, -1).Draw(t, fmt.Sprintf("selVal%d", i))
	}
	if len(sel) == 0 {
		return SourceBinding{}
	}
	return SourceBinding{Selectors: sel}
}

func genWIBTime(t *rapid.T, label string) time.Time {
	return time.Date(
		rapid.IntRange(2020, 2030).Draw(t, label+".y"),
		time.Month(rapid.IntRange(1, 12).Draw(t, label+".mo")),
		rapid.IntRange(1, 28).Draw(t, label+".d"),
		rapid.IntRange(0, 23).Draw(t, label+".h"),
		rapid.IntRange(0, 59).Draw(t, label+".mi"),
		rapid.IntRange(0, 59).Draw(t, label+".s"),
		0, wib)
}

func genWIBString(t *rapid.T, label string) string {
	return genWIBTime(t, label).Format(time.RFC3339)
}

func sortedKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func equalSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// extractStringLiterals scans a rendered expression and returns the resolved contents of every
// double-quoted string literal, or ok=false if a literal is unterminated or carries an escape the
// renderer never emits. The renderer only ever produces the escapes \\ and \", so a user value
// that reached the query unescaped would make this fail — which is exactly the injection safety
// P-f asserts.
func extractStringLiterals(expr string) ([]string, bool) {
	var lits []string
	for i := 0; i < len(expr); {
		if expr[i] != '"' {
			i++
			continue
		}
		i++ // past the opening quote
		var sb strings.Builder
		closed := false
		for i < len(expr) {
			ch := expr[i]
			if ch == '\\' {
				if i+1 >= len(expr) {
					return nil, false
				}
				nx := expr[i+1]
				if nx != '\\' && nx != '"' {
					return nil, false
				}
				sb.WriteByte(nx)
				i += 2
				continue
			}
			if ch == '"' {
				closed = true
				i++
				break
			}
			sb.WriteByte(ch)
			i++
		}
		if !closed {
			return nil, false
		}
		lits = append(lits, sb.String())
	}
	return lits, true
}
