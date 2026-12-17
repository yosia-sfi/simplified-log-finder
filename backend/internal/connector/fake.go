package connector

import (
	"context"
	"errors"
	"time"
)

// ErrBusy and ErrTimeout are the two failure signals a Source can raise that the search
// orchestration treats specially: ErrBusy maps to 429 source_busy (too many concurrent
// searches, Req 23.5) and ErrTimeout maps to a partial result with the Source named (Req 14.3).
var (
	ErrBusy    = errors.New("source is busy: too many concurrent searches")
	ErrTimeout = errors.New("source timed out")
)

// Fake is a deterministic Connector used on the laptop phase (FINDER_FAKE_SOURCE=1) and in
// provider/handler tests. It never reaches a real Loki. Set the exported fields to shape a
// response, then inject it into query.Service. All fields are safe to set directly in tests.
type Fake struct {
	SourceKind    string // Kind() value; defaults to "loki"
	Lines         []Line
	MoreAvailable bool
	Partial       bool
	Err           error // when set, Query and Health return it (use ErrBusy or ErrTimeout)
}

// DummyLines returns a few placeholder lines for the laptop phase. They carry no secret or real
// log content (log hygiene, DD-22).
func DummyLines() []Line {
	base := time.Date(2026, 11, 20, 8, 0, 33, 0, time.UTC)
	return []Line{
		{Time: base, Labels: map[string]string{"app": "demo"}, Raw: "demo line 1 (fake source)"},
		{Time: base.Add(time.Minute), Labels: map[string]string{"app": "demo"}, Raw: "demo line 2 (fake source)"},
		{Time: base.Add(2 * time.Minute), Labels: map[string]string{"app": "demo"}, Raw: "demo line 3 (fake source)"},
	}
}

// NewFake builds a Fake that returns the dummy lines above.
func NewFake() *Fake { return &Fake{Lines: DummyLines()} }

func (f *Fake) Kind() string {
	if f.SourceKind == "" {
		return "loki"
	}
	return f.SourceKind
}

func (f *Fake) Query(ctx context.Context, _ Query) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if f.Err != nil {
		return Result{}, f.Err
	}
	return Result{Lines: f.Lines, MoreAvailable: f.MoreAvailable, Partial: f.Partial}, nil
}

func (f *Fake) Health(context.Context) error { return f.Err }
