package access

import (
	"context"
	"errors"
	"testing"
	"time"
)

func newSessions(g Grants) (*Sessions, *MemSessionStore, *time.Time) {
	st := NewMemSessionStore()
	s := NewSessions(st, g, 30*time.Minute)
	clock := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	return s, st, &clock
}

func TestSessionCreateAndValidate(t *testing.T) {
	s, _, _ := newSessions(newFake())
	ctx := context.Background()
	sess, err := s.Create(ctx, "u1")
	if err != nil || len(sess.ID) < 43 { // 32 bytes base64url = 43 chars
		t.Fatalf("session = %+v err %v", sess, err)
	}
	got, err := s.Validate(ctx, sess.ID)
	if err != nil || got.UserID != "u1" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.Validate(ctx, "nope"); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestIdleTimeoutEndsSessionAndRequestsExtendIt(t *testing.T) {
	s, _, clock := newSessions(newFake())
	ctx := context.Background()
	sess, _ := s.Create(ctx, "u1")

	*clock = clock.Add(20 * time.Minute)
	if _, err := s.Validate(ctx, sess.ID); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(20 * time.Minute) // 40 minutes since creation, 20 since last use
	if _, err := s.Validate(ctx, sess.ID); err != nil {
		t.Fatalf("activity must extend the session: %v", err)
	}
	*clock = clock.Add(31 * time.Minute)
	if _, err := s.Validate(ctx, sess.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("idle session must end: %v", err)
	}
}

func TestDisablingAccountEndsSessionOnNextRequest(t *testing.T) {
	g := newFake()
	s, st, _ := newSessions(g)
	ctx := context.Background()
	a, _ := s.Create(ctx, "u1")
	b, _ := s.Create(ctx, "u1")
	g.disabled["u1"] = true
	if _, err := s.Validate(ctx, a.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("err = %v", err)
	}
	if _, err := st.Get(ctx, b.ID); !errors.Is(err, ErrNoSession) {
		t.Fatal("all sessions of the disabled account must be removed")
	}
}

func TestCSRF(t *testing.T) {
	sess := Session{CSRF: "abc"}
	if err := CheckCSRF(sess, "abc"); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"", "abd", "abcd"} {
		if err := CheckCSRF(sess, h); !errors.Is(err, ErrCSRF) {
			t.Errorf("header %q accepted", h)
		}
	}
}

func TestSessionIDsAreUnique(t *testing.T) {
	s, _, _ := newSessions(newFake())
	a, _ := s.Create(context.Background(), "u")
	b, _ := s.Create(context.Background(), "u")
	if a.ID == b.ID || a.CSRF == b.CSRF {
		t.Fatal("ids and csrf tokens must be random")
	}
}
