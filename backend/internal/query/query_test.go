package query

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/connector"
)

var now = time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)

func fs(kind, at string, ids ...string) FilterSet {
	f := FilterSet{Time: TimeSpec{Kind: kind, At: at}, Environment: "uat"}
	for _, v := range ids {
		f.Identifiers = append(f.Identifiers, Identifier{Type: "cif", Value: v})
	}
	return f
}

func TestResolveWindow(t *testing.T) {
	cases := []struct {
		name      string
		fs        FilterSet
		confirmed bool
		wantErr   error
	}{
		{"exact ok", fs("exact", "2026-11-20T15:00:33+07:00", "123"), false, nil},
		{"approximate ok", fs("approximate", "2026-11-20T15:00:33+07:00"), false, nil},
		{"vague not confirmed", fs("vague", "2026-11-20T15:00:33+07:00"), false, ErrConfirmNeeded},
		{"vague confirmed ok", fs("vague", "2026-11-20T15:00:33+07:00"), true, nil},
		{"none with identifier needs window", fs("none", "", "123"), false, ErrWindowRequired},
		{"none without anything is missing", fs("none", ""), false, ErrMissingFilters},
		{"absent without anything is missing", fs("", ""), false, ErrMissingFilters},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := Resolve(tc.fs, tc.confirmed, now, DefaultParams())
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestResolveExplicitOversizedRange(t *testing.T) {
	f := FilterSet{Environment: "uat", Time: TimeSpec{
		Kind: "exact", From: "2026-11-20T00:00:00+07:00", To: "2026-11-23T00:00:00+07:00"}}
	_, maxHours, err := Resolve(f, false, now, DefaultParams())
	if !errors.Is(err, ErrWindowTooLarge) || maxHours != MaxWindowHours {
		t.Fatalf("err = %v, maxHours = %d", err, maxHours)
	}
	// A small explicit range is accepted.
	f.Time.To = "2026-11-20T02:00:00+07:00"
	if _, _, err := Resolve(f, false, now, DefaultParams()); err != nil {
		t.Fatalf("small range: %v", err)
	}
}

func TestWindowWIB(t *testing.T) {
	w, _, err := Resolve(fs("exact", "2026-11-20T15:00:33+07:00"), false, now, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	from, to := w.WIB()
	if from != "2026-11-20T14:55:33+07:00" || to != "2026-11-20T15:05:33+07:00" {
		t.Fatalf("window = %s .. %s", from, to)
	}
}

func TestSearchReadsLinesFromConnector(t *testing.T) {
	svc := NewService(&connector.Fake{Lines: []connector.Line{{Raw: "a"}, {Raw: "b"}, {Raw: "c"}}}, DefaultCap)
	out, err := svc.Search(context.Background(), Window{From: now, To: now.Add(time.Minute)}, FilterSet{Environment: "uat"}, SourceBinding{}, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) != 3 || out.NothingFound || out.MoreAvailable || out.Partial {
		t.Fatalf("out = %+v", out)
	}
	if len(out.Sources) != 1 || !out.Sources[0].OK || out.Sources[0].Name != "loki" {
		t.Fatalf("sources = %+v", out.Sources)
	}
}

func TestSearchNothingFound(t *testing.T) {
	svc := NewService(&connector.Fake{}, DefaultCap)
	out, _ := svc.Search(context.Background(), Window{}, FilterSet{}, SourceBinding{}, DefaultParams())
	if !out.NothingFound || len(out.Lines) != 0 {
		t.Fatalf("out = %+v", out)
	}
}

func TestSearchCapTrimsAndFlagsMore(t *testing.T) {
	svc := NewService(&connector.Fake{Lines: []connector.Line{{Raw: "a"}, {Raw: "b"}, {Raw: "c"}}}, 2)
	capParams := DefaultParams()
	capParams.ResultCap = 2
	out, _ := svc.Search(context.Background(), Window{}, FilterSet{}, SourceBinding{}, capParams)
	if len(out.Lines) != 2 || !out.MoreAvailable {
		t.Fatalf("out = %+v", out)
	}
}

func TestSearchTimeoutIsPartial(t *testing.T) {
	svc := NewService(&connector.Fake{Err: connector.ErrTimeout}, DefaultCap)
	out, err := svc.Search(context.Background(), Window{}, FilterSet{}, SourceBinding{}, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if !out.Partial || len(out.Sources) != 1 || out.Sources[0].OK {
		t.Fatalf("out = %+v", out)
	}
}

func TestSearchBusyIsError(t *testing.T) {
	svc := NewService(&connector.Fake{Err: connector.ErrBusy}, DefaultCap)
	if _, err := svc.Search(context.Background(), Window{}, FilterSet{}, SourceBinding{}, DefaultParams()); !errors.Is(err, ErrSourceBusy) {
		t.Fatalf("err = %v, want ErrSourceBusy", err)
	}
}

func TestSearchNilConnectorReportsUnavailable(t *testing.T) {
	svc := NewService(nil, DefaultCap)
	out, err := svc.Search(context.Background(), Window{}, FilterSet{}, SourceBinding{}, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if !out.Partial || out.Sources[0].OK || out.Sources[0].Message == nil {
		t.Fatalf("out = %+v", out)
	}
}

func TestMemHistoryNewestFirstPerUser(t *testing.T) {
	h := NewMemHistory()
	ctx := context.Background()
	h.now = func() time.Time { return now }
	if _, err := h.Add(ctx, "u1", "bcas", "uat", "manual", json.RawMessage(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	h.now = func() time.Time { return now.Add(time.Minute) }
	r2, _ := h.Add(ctx, "u1", "bcas", "uat", "manual", json.RawMessage(`{"a":2}`))
	h.now = func() time.Time { return now.Add(2 * time.Minute) }
	_, _ = h.Add(ctx, "u2", "bcas", "uat", "manual", json.RawMessage(`{"a":3}`))

	got, _ := h.List(ctx, "u1", "bcas")
	if len(got) != 2 || got[0].ID != r2.ID {
		t.Fatalf("history = %+v", got)
	}
	// u1 sees nothing for a project they have not searched.
	if other, _ := h.List(ctx, "u1", "other"); len(other) != 0 {
		t.Fatalf("other project leaked: %+v", other)
	}
}
