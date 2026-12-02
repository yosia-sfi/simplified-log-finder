package access

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

// Session is a server-side session row (design: Sessions).
type Session struct {
	ID        string
	UserID    string
	CSRF      string
	CreatedAt time.Time
	LastSeen  time.Time
}

// SessionStore persists sessions. Disabling or removing an account must delete its rows
// in the same transaction as the account change (Req 2.2); DeleteByUser serves that.
type SessionStore interface {
	Insert(ctx context.Context, s Session) error
	Get(ctx context.Context, id string) (Session, error)
	Touch(ctx context.Context, id string, at time.Time) error
	Delete(ctx context.Context, id string) error
	DeleteByUser(ctx context.Context, userID string) error
}

var (
	ErrNoSession       = errors.New("no session")
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrCSRF            = errors.New("csrf token missing or wrong")
)

// Sessions issues and validates sessions.
type Sessions struct {
	store       SessionStore
	grants      Grants
	IdleTimeout time.Duration // session_idle_timeout, default 30 minutes (N-014)
	now         func() time.Time
}

func NewSessions(s SessionStore, g Grants, idle time.Duration) *Sessions {
	if idle <= 0 {
		idle = 30 * time.Minute
	}
	return &Sessions{store: s, grants: g, IdleTimeout: idle, now: time.Now}
}

func token(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Create starts a session with a 128-bit-or-longer opaque ID and a per-session CSRF token.
func (s *Sessions) Create(ctx context.Context, userID string) (Session, error) {
	id, err := token(32) // 256 bits
	if err != nil {
		return Session{}, err
	}
	csrf, err := token(32)
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	sess := Session{ID: id, UserID: userID, CSRF: csrf, CreatedAt: now, LastSeen: now}
	return sess, s.store.Insert(ctx, sess)
}

// Validate returns the session for id, extending last_seen. It fails when the session is
// unknown, idle for longer than the timeout, or its account is disabled (Req 1.4, 2.2).
func (s *Sessions) Validate(ctx context.Context, id string) (Session, error) {
	sess, err := s.store.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNoSession) {
			return Session{}, ErrUnauthenticated
		}
		return Session{}, err
	}
	now := s.now()
	if now.Sub(sess.LastSeen) > s.IdleTimeout {
		_ = s.store.Delete(ctx, id)
		return Session{}, ErrUnauthenticated
	}
	dis, err := s.grants.Disabled(ctx, sess.UserID)
	if err != nil {
		return Session{}, err
	}
	if dis {
		_ = s.store.DeleteByUser(ctx, sess.UserID)
		return Session{}, ErrUnauthenticated
	}
	if err := s.store.Touch(ctx, id, now); err != nil {
		return Session{}, err
	}
	sess.LastSeen = now
	return sess, nil
}

// CheckCSRF compares the header token to the session token in constant time.
func CheckCSRF(sess Session, header string) error {
	if header == "" || subtle.ConstantTimeCompare([]byte(sess.CSRF), []byte(header)) != 1 {
		return ErrCSRF
	}
	return nil
}

func (s *Sessions) End(ctx context.Context, id string) error { return s.store.Delete(ctx, id) }

// MemSessionStore is an in-memory SessionStore for tests.
type MemSessionStore struct {
	mu sync.Mutex
	m  map[string]Session
}

func NewMemSessionStore() *MemSessionStore { return &MemSessionStore{m: map[string]Session{}} }

func (m *MemSessionStore) Insert(_ context.Context, s Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.m[s.ID] = s
	return nil
}
func (m *MemSessionStore) Get(_ context.Context, id string) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.m[id]; ok {
		return s, nil
	}
	return Session{}, ErrNoSession
}
func (m *MemSessionStore) Touch(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.m[id]
	if !ok {
		return ErrNoSession
	}
	s.LastSeen = at
	m.m[id] = s
	return nil
}
func (m *MemSessionStore) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.m, id)
	return nil
}
func (m *MemSessionStore) DeleteByUser(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.m {
		if s.UserID == userID {
			delete(m.m, id)
		}
	}
	return nil
}
