package query

import (
	"regexp"
	"sort"
	"strings"
)

// Mapping is the vocabulary entry the validator needs: an identifier type and the RE2 pattern its
// value must match (the value_format from Identifier_Mapping, Req 12). An empty ValueFormat means
// any non-blank value is accepted for that type.
type Mapping struct {
	Type        string
	ValueFormat string
}

// Vocabulary is the set of identifier types a Project defines, keyed by type. It is built from the
// Project's Identifier_Mapping rows and is the single source of truth for what the validator
// accepts — manual and natural-language Filter_Sets are checked against the SAME vocabulary with
// the SAME function, so they get an identical verdict (property P-d, Req 6.5/10.5/10.7).
type Vocabulary struct {
	types map[string]*regexp.Regexp // type -> compiled value_format (nil when no format)
}

// NewVocabulary compiles the mappings into a Vocabulary. A mapping whose value_format does not
// compile is treated as "no format" (accept any non-blank value) rather than rejected here;
// Identifier_Mapping validation already rejects uncompilable patterns at write time.
func NewVocabulary(mappings []Mapping) Vocabulary {
	v := Vocabulary{types: make(map[string]*regexp.Regexp, len(mappings))}
	for _, m := range mappings {
		var re *regexp.Regexp
		if strings.TrimSpace(m.ValueFormat) != "" {
			if c, err := regexp.Compile(m.ValueFormat); err == nil {
				re = c
			}
		}
		v.types[m.Type] = re
	}
	return v
}

// Empty reports whether the Project has no identifier types configured yet. The search handler
// skips identifier-value validation for such (un-onboarded) Projects so that onboarding order does
// not change the HTTP contract; the validator itself still rejects unknown types (see P-d).
func (v Vocabulary) Empty() bool { return len(v.types) == 0 }

func (v Vocabulary) knownTypes() string {
	ks := make([]string, 0, len(v.types))
	for k := range v.types {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, ", ")
}

// ValidateIdentifiers checks every identifier value against its type's pattern and the Project
// vocabulary. It returns a FieldError for each offending identifier: an unknown type, a blank
// value, or a value outside its type's value_format. An empty result means every identifier is
// acceptable. This is the one validator both the manual and the (future) NL path call (P-d).
func ValidateIdentifiers(fs FilterSet, v Vocabulary) []FieldError {
	var out []FieldError
	for _, id := range fs.Identifiers {
		val := strings.TrimSpace(id.Value)
		if val == "" {
			out = append(out, FieldError{"identifiers", "each identifier needs a non-empty value", "An identifier is missing its value."})
			continue
		}
		re, known := v.types[id.Type]
		if !known {
			out = append(out, FieldError{"identifiers", "one of: " + v.knownTypes(), "Unknown identifier type \"" + id.Type + "\" for this Project."})
			continue
		}
		if re != nil && !re.MatchString(val) {
			out = append(out, FieldError{"identifiers." + id.Type, re.String(), "The value does not match the expected format for \"" + id.Type + "\"."})
		}
	}
	return out
}
