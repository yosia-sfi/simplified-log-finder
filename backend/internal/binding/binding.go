// Package binding manages Source_Bindings: the non-secret description of where an Environment's logs live (Req 5, DD-20).
// A binding is disabled until DevOps and a lead have approved it; only then does the Environment become available (Req 5.6).
package binding

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Binding is the API and storage shape. It never holds a secret: SecretRef names a secret file or
// environment variable on the host.
type Binding struct {
	ID             string          `json:"id"`
	Environment    string          `json:"environment"`
	Kind           string          `json:"kind"` // loki or db
	Endpoint       string          `json:"endpoint"`
	AuthType       string          `json:"auth_type"` // none, basic, bearer, header
	SecretRef      string          `json:"secret_ref"`
	Selectors      json.RawMessage `json:"selectors"`
	Limits         json.RawMessage `json:"limits"`
	ApprovedDevOps string          `json:"approved_by_devops,omitempty"` // account id of the DevOps approver
	ApprovedLead   string          `json:"approved_by_lead,omitempty"`   // name of the Developer lead who approved
	ApprovedAt     *time.Time      `json:"approved_at,omitempty"`
	Enabled        bool            `json:"enabled"`
}

var (
	ErrInvalid    = errors.New("invalid binding")
	ErrNotFound   = errors.New("binding not found")
	ErrNotApprove = errors.New("a binding cannot be enabled without DevOps and lead approval")
)

// Store persists bindings.
type Store interface {
	List(ctx context.Context, project string) ([]Binding, error)
	Get(ctx context.Context, project, id string) (Binding, error)
	// Create inserts a disabled binding. It fails with ErrInvalid if the Environment is unknown.
	Create(ctx context.Context, project string, b Binding) (Binding, error)
	// Update replaces the editable fields, the approval fields and Enabled. It must set the
	// Environment state to available when Enabled is true and to not_available otherwise,
	// in the same transaction.
	Update(ctx context.Context, project string, b Binding) error
}

// secretRefPattern allows names like FINDER_LOKI_TOKEN or /run/secrets/loki_token, not values.
var secretRefPattern = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,200}$`)

// possibleSecret flags values that look like an inline credential rather than a name.
var possibleSecret = regexp.MustCompile(`(?i)(^eyJ|^glsa_|^Bearer\s|password=|token=)`)

// Validate checks a binding for storage. It enforces that no secret value is stored (DD-20).
func Validate(b Binding) error {
	if b.Environment == "" {
		return wrap("environment is required")
	}
	if b.Kind != "loki" && b.Kind != "db" {
		return wrap("kind must be loki or db")
	}
	u, err := url.Parse(b.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return wrap("endpoint must be an http or https URL")
	}
	if u.User != nil {
		return wrap("endpoint must not carry credentials; use secret_ref")
	}
	switch b.AuthType {
	case "none", "basic", "bearer", "header":
	default:
		return wrap("auth_type must be none, basic, bearer or header")
	}
	if b.AuthType != "none" {
		if b.SecretRef == "" {
			return wrap("secret_ref is required when auth_type is not none")
		}
	}
	if b.SecretRef != "" {
		if possibleSecret.MatchString(b.SecretRef) || !secretRefPattern.MatchString(b.SecretRef) {
			return wrap("secret_ref must name an environment variable or secret file, never the secret itself")
		}
	}
	for name, raw := range map[string]json.RawMessage{"selectors": b.Selectors, "limits": b.Limits} {
		if len(raw) == 0 {
			continue
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			return wrap(name + " must be a JSON object")
		}
	}
	return nil
}

func wrap(msg string) error { return &invalidErr{msg} }

type invalidErr struct{ msg string }

func (e *invalidErr) Error() string        { return e.msg }
func (e *invalidErr) Is(target error) bool { return target == ErrInvalid }

// CanEnable reports whether the approval fields allow enabling (Req 5.6, D5-02: approvals gate the binding).
func CanEnable(b Binding) error {
	if b.ApprovedDevOps == "" || strings.TrimSpace(b.ApprovedLead) == "" || b.ApprovedAt == nil {
		return ErrNotApprove
	}
	return nil
}

// Service applies the rules around a Store and writes audit entries through Auditor.
type Auditor interface {
	Record(ctx context.Context, actor, action, project, environment string, detail map[string]any) error
}

type Service struct {
	store Store
	audit Auditor
	now   func() time.Time
}

func NewService(s Store, a Auditor) *Service { return &Service{store: s, audit: a, now: time.Now} }

func (s *Service) List(ctx context.Context, project string) ([]Binding, error) {
	return s.store.List(ctx, project)
}

func (s *Service) Create(ctx context.Context, actor, project string, b Binding) (Binding, error) {
	b.Enabled, b.ApprovedDevOps, b.ApprovedLead, b.ApprovedAt = false, "", "", nil
	if err := Validate(b); err != nil {
		return Binding{}, err
	}
	out, err := s.store.Create(ctx, project, b)
	if err != nil {
		return Binding{}, err
	}
	_ = s.audit.Record(ctx, actor, "binding.create", project, b.Environment,
		map[string]any{"binding_id": out.ID, "kind": b.Kind, "endpoint": b.Endpoint})
	return out, nil
}

// Patch carries the fields an admin may change. nil means unchanged.
type Patch struct {
	Endpoint     *string
	AuthType     *string
	SecretRef    *string
	Selectors    json.RawMessage
	Limits       json.RawMessage
	ApprovedBy   *string // DevOps account id, recorded as approver
	ApprovedLead *string
	Enabled      *bool
}

func (s *Service) Update(ctx context.Context, actor, project, id string, p Patch) (Binding, error) {
	cur, err := s.store.Get(ctx, project, id)
	if err != nil {
		return Binding{}, err
	}
	prev := cur
	if p.Endpoint != nil {
		cur.Endpoint = *p.Endpoint
	}
	if p.AuthType != nil {
		cur.AuthType = *p.AuthType
	}
	if p.SecretRef != nil {
		cur.SecretRef = *p.SecretRef
	}
	if len(p.Selectors) > 0 {
		cur.Selectors = p.Selectors
	}
	if len(p.Limits) > 0 {
		cur.Limits = p.Limits
	}
	approvalChanged := false
	if p.ApprovedBy != nil {
		cur.ApprovedDevOps, approvalChanged = *p.ApprovedBy, true
	}
	if p.ApprovedLead != nil {
		cur.ApprovedLead, approvalChanged = *p.ApprovedLead, true
	}
	if approvalChanged && cur.ApprovedDevOps != "" && cur.ApprovedLead != "" {
		t := s.now().UTC()
		cur.ApprovedAt = &t
	}
	// Changing where the binding points invalidates earlier approval and disables it.
	if (p.Endpoint != nil && *p.Endpoint != prev.Endpoint) || (p.SecretRef != nil && *p.SecretRef != prev.SecretRef) ||
		(p.AuthType != nil && *p.AuthType != prev.AuthType) {
		if !approvalChanged {
			cur.ApprovedDevOps, cur.ApprovedLead, cur.ApprovedAt, cur.Enabled = "", "", nil, false
		}
	}
	if p.Enabled != nil {
		cur.Enabled = *p.Enabled
	}
	if err := Validate(cur); err != nil {
		return Binding{}, err
	}
	if cur.Enabled {
		if err := CanEnable(cur); err != nil {
			return Binding{}, err
		}
	}
	if err := s.store.Update(ctx, project, cur); err != nil {
		return Binding{}, err
	}
	_ = s.audit.Record(ctx, actor, "binding.update", project, cur.Environment, map[string]any{
		"binding_id": id, "previous_endpoint": prev.Endpoint, "endpoint": cur.Endpoint,
		"previous_enabled": prev.Enabled, "enabled": cur.Enabled,
		"approved_by_lead": cur.ApprovedLead, "approved_by_devops": cur.ApprovedDevOps,
	})
	return cur, nil
}

// MemStore is an in-memory Store for tests.
type MemStore struct {
	rows   map[string]Binding
	envOf  map[string]string // binding id -> project
	States map[string]string // environment -> state
	n      int
	Known  map[string]bool // project|environment that exist
}

func NewMemStore(known ...string) *MemStore {
	m := &MemStore{rows: map[string]Binding{}, envOf: map[string]string{}, States: map[string]string{}, Known: map[string]bool{}}
	for _, k := range known {
		m.Known[k] = true
	}
	return m
}

func (m *MemStore) List(_ context.Context, project string) ([]Binding, error) {
	var out []Binding
	for id, b := range m.rows {
		if m.envOf[id] == project {
			out = append(out, b)
		}
	}
	return out, nil
}
func (m *MemStore) Get(_ context.Context, project, id string) (Binding, error) {
	if b, ok := m.rows[id]; ok && m.envOf[id] == project {
		return b, nil
	}
	return Binding{}, ErrNotFound
}
func (m *MemStore) Create(_ context.Context, project string, b Binding) (Binding, error) {
	if !m.Known[project+"|"+b.Environment] {
		return Binding{}, wrap("unknown Environment")
	}
	m.n++
	b.ID = "b" + string(rune('0'+m.n))
	m.rows[b.ID], m.envOf[b.ID] = b, project
	return b, nil
}
func (m *MemStore) Update(_ context.Context, project string, b Binding) error {
	if m.envOf[b.ID] != project {
		return ErrNotFound
	}
	m.rows[b.ID] = b
	if b.Enabled {
		m.States[project+"|"+b.Environment] = "available"
	} else {
		m.States[project+"|"+b.Environment] = "not_available"
	}
	return nil
}
