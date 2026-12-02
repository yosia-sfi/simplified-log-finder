package config

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type fakeAudit struct{ events []AuditEvent }

func (f *fakeAudit) Record(_ context.Context, e AuditEvent) error {
	f.events = append(f.events, e)
	return nil
}

func newSvc() (*Service, *fakeAudit) {
	a := &fakeAudit{}
	return NewService(NewMemStore(), a), a
}

func TestPutCreatesIncreasingVersionsAndOneActive(t *testing.T) {
	s, _ := newSvc()
	ctx := context.Background()
	v1, err := s.Put(ctx, "bcas", KindParams, json.RawMessage(`{"max_range":"1h"}`), "alice")
	if err != nil || v1.Number != 1 || !v1.Active {
		t.Fatalf("v1 = %+v, err %v", v1, err)
	}
	v2, err := s.Put(ctx, "bcas", KindParams, json.RawMessage(`{"max_range":"2h"}`), "alice")
	if err != nil || v2.Number != 2 || !v2.Active {
		t.Fatalf("v2 = %+v, err %v", v2, err)
	}
	act, _ := s.Active(ctx, "bcas", KindParams)
	if act.Number != 2 {
		t.Fatalf("active = %d, want 2", act.Number)
	}
	old, _ := s.store.Get(ctx, "bcas", KindParams, 1)
	if old.Active {
		t.Fatal("version 1 must be inactive")
	}
}

func TestAuditCarriesPreviousValue(t *testing.T) {
	s, a := newSvc()
	ctx := context.Background()
	_, _ = s.Put(ctx, "bcas", KindParams, json.RawMessage(`{"a":1}`), "alice")
	_, _ = s.Put(ctx, "bcas", KindParams, json.RawMessage(`{"a":2}`), "bob")
	if len(a.events) != 2 {
		t.Fatalf("events = %d, want 2", len(a.events))
	}
	e := a.events[1]
	if e.Actor != "bob" || e.Detail["previous_version"] != 1 {
		t.Fatalf("event = %+v", e)
	}
	if string(e.Detail["previous_value"].(json.RawMessage)) != `{"a":1}` {
		t.Fatalf("previous value = %v", e.Detail["previous_value"])
	}
}

func TestVersionsAreIndependentPerProjectAndKind(t *testing.T) {
	s, _ := newSvc()
	ctx := context.Background()
	_, _ = s.Put(ctx, "bcas", KindParams, json.RawMessage(`{}`), "a")
	v, _ := s.Put(ctx, "other", KindParams, json.RawMessage(`{}`), "a")
	w, _ := s.Put(ctx, "bcas", KindView, json.RawMessage(`{}`), "a")
	if v.Number != 1 || w.Number != 1 {
		t.Fatalf("numbers = %d, %d, want 1, 1", v.Number, w.Number)
	}
}

func TestRejectsBadKindAndBody(t *testing.T) {
	s, _ := newSvc()
	ctx := context.Background()
	if _, err := s.Put(ctx, "p", Kind("nope"), json.RawMessage(`{}`), "a"); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("err = %v", err)
	}
	for _, body := range []string{`not json`, `[1,2]`, `null`, `"x"`} {
		if _, err := s.Put(ctx, "p", KindParams, json.RawMessage(body), "a"); !errors.Is(err, ErrInvalidBody) {
			t.Errorf("body %q: err = %v", body, err)
		}
	}
}

func TestParserRulesInactiveUntilReviewed(t *testing.T) {
	s, a := newSvc()
	ctx := context.Background()
	v, err := s.Put(ctx, "bcas", KindParser, json.RawMessage(`{"steps":[]}`), "dev")
	if err != nil || v.Active {
		t.Fatalf("parser rules must start inactive: %+v %v", v, err)
	}
	if _, err := s.Active(ctx, "bcas", KindParser); !errors.Is(err, ErrNoVersion) {
		t.Fatalf("no active parser rules yet, err = %v", err)
	}
	if err := s.Review(ctx, "bcas", KindParser, 1, ""); !errors.Is(err, ErrReviewMissing) {
		t.Fatalf("review without reviewer, err = %v", err)
	}
	if err := s.Review(ctx, "bcas", KindParser, 1, "lead"); err != nil {
		t.Fatal(err)
	}
	act, err := s.Active(ctx, "bcas", KindParser)
	if err != nil || act.ReviewedBy != "lead" {
		t.Fatalf("active = %+v err %v", act, err)
	}
	if got := a.events[len(a.events)-1].Action; got != "config.activate" {
		t.Fatalf("last action = %s", got)
	}
}
