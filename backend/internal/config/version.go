// Package config holds per-Project configuration with versioned changes (Req 5, DD-15).
package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Kind is a versioned configuration document type.
type Kind string

const (
	KindMasking Kind = "masking_rules"
	KindParser  Kind = "parser_rules"
	KindView    Kind = "view_fields"
	KindParams  Kind = "params"
)

var validKinds = map[Kind]bool{KindMasking: true, KindParser: true, KindView: true, KindParams: true}

var (
	ErrInvalidKind   = errors.New("invalid config kind")
	ErrInvalidBody   = errors.New("config body is not a valid JSON object")
	ErrNoVersion     = errors.New("no such config version")
	ErrReviewMissing = errors.New("parser rule set needs a Developer review before it can be activated")
)

// Version is one stored version of a configuration document.
type Version struct {
	Project    string
	Kind       Kind
	Number     int
	Body       json.RawMessage
	Author     string
	ReviewedBy string
	Active     bool
	At         time.Time
}

// Store persists versions. Exactly one version per (Project, Kind) is active.
type Store interface {
	// Latest returns the highest version number, or ErrNoVersion.
	Latest(ctx context.Context, project string, kind Kind) (Version, error)
	// Active returns the active version, or ErrNoVersion.
	Active(ctx context.Context, project string, kind Kind) (Version, error)
	// Get returns a specific version, or ErrNoVersion.
	Get(ctx context.Context, project string, kind Kind, number int) (Version, error)
	// Insert adds a new version. If v.Active, the previous active version is deactivated in the same step.
	Insert(ctx context.Context, v Version) error
	// Activate makes an existing version the active one.
	Activate(ctx context.Context, project string, kind Kind, number int, reviewedBy string) error
}

// AuditEvent is the part of an audit entry that configuration changes produce (Req 5.4, 26.1).
type AuditEvent struct {
	Actor   string
	Action  string
	Project string
	Detail  map[string]any
}

// Auditor records audit entries. The real implementation is in package audit.
type Auditor interface {
	Record(ctx context.Context, e AuditEvent) error
}

// Service creates versions and writes an audit entry with the previous value for every change.
type Service struct {
	store Store
	audit Auditor
	now   func() time.Time
}

func NewService(s Store, a Auditor) *Service {
	return &Service{store: s, audit: a, now: time.Now}
}

// Put stores body as the next version of (project, kind).
// Parser rule sets are stored inactive until Review is called (N-013 f); other kinds become active at once.
// The audit entry carries the previous active value.
func (s *Service) Put(ctx context.Context, project string, kind Kind, body json.RawMessage, author string) (Version, error) {
	if !validKinds[kind] {
		return Version{}, ErrInvalidKind
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil || obj == nil {
		return Version{}, ErrInvalidBody
	}

	next := 1
	if latest, err := s.store.Latest(ctx, project, kind); err == nil {
		next = latest.Number + 1
	} else if !errors.Is(err, ErrNoVersion) {
		return Version{}, err
	}

	var previous json.RawMessage
	prevNumber := 0
	if act, err := s.store.Active(ctx, project, kind); err == nil {
		previous, prevNumber = act.Body, act.Number
	} else if !errors.Is(err, ErrNoVersion) {
		return Version{}, err
	}

	v := Version{
		Project: project, Kind: kind, Number: next, Body: body, Author: author,
		Active: kind != KindParser, At: s.now(),
	}
	if err := s.store.Insert(ctx, v); err != nil {
		return Version{}, err
	}
	if err := s.audit.Record(ctx, AuditEvent{
		Actor: author, Action: "config.put", Project: project,
		Detail: map[string]any{
			"kind": string(kind), "version": next, "active": v.Active,
			"previous_version": prevNumber, "previous_value": previous,
		},
	}); err != nil {
		return Version{}, fmt.Errorf("audit: %w", err)
	}
	return v, nil
}

// Review activates a stored version after a Developer review (parser rule sets, N-013 f).
func (s *Service) Review(ctx context.Context, project string, kind Kind, number int, reviewer string) error {
	if reviewer == "" {
		return ErrReviewMissing
	}
	cur, err := s.store.Get(ctx, project, kind, number)
	if err != nil {
		return err
	}
	var previous json.RawMessage
	prevNumber := 0
	if act, err := s.store.Active(ctx, project, kind); err == nil {
		previous, prevNumber = act.Body, act.Number
	}
	if err := s.store.Activate(ctx, project, kind, cur.Number, reviewer); err != nil {
		return err
	}
	return s.audit.Record(ctx, AuditEvent{
		Actor: reviewer, Action: "config.activate", Project: project,
		Detail: map[string]any{
			"kind": string(kind), "version": number,
			"previous_version": prevNumber, "previous_value": previous,
		},
	})
}

// Active returns the active document, or ErrNoVersion.
func (s *Service) Active(ctx context.Context, project string, kind Kind) (Version, error) {
	return s.store.Active(ctx, project, kind)
}
