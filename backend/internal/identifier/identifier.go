// Package identifier manages Identifier_Mapping rows: the per-Project list of identifier types a
// searcher can filter by (CIF, account, ...) and how each maps onto a Loki label (contract A4).
// It mirrors package binding: a Store with an in-memory and a PostgreSQL implementation, plus a
// Service that validates and audits. Per-row CRUD; no versioning (D1).
package identifier

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
)

// Identifier is the API and storage shape (contract A4).
type Identifier struct {
	ID          string `json:"id"`
	Type        string `json:"type"`         // machine key, unique per Project, e.g. "cif"
	Label       string `json:"label"`        // human label, e.g. "CIF"
	LokiLabel   string `json:"loki_label"`   // the Loki stream label it maps to, e.g. "customer_id"
	ValueFormat string `json:"value_format"` // optional regular expression the value must match
}

var (
	ErrInvalid  = errors.New("invalid identifier")
	ErrNotFound = errors.New("identifier not found")
)

// InvalidError names the field that failed validation so the handler can report details.field.
type InvalidError struct {
	Field string
	Msg   string
}

func (e *InvalidError) Error() string        { return e.Msg }
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

// Store persists identifiers per Project.
type Store interface {
	List(ctx context.Context, project string) ([]Identifier, error)
	Get(ctx context.Context, project, id string) (Identifier, error)
	Create(ctx context.Context, project string, i Identifier) (Identifier, error)
	Update(ctx context.Context, project string, i Identifier) error
}

// Validate checks an identifier for storage.
func Validate(i Identifier) error {
	if strings.TrimSpace(i.Type) == "" {
		return &InvalidError{"type", "type is required"}
	}
	if strings.TrimSpace(i.Label) == "" {
		return &InvalidError{"label", "label is required"}
	}
	if strings.TrimSpace(i.LokiLabel) == "" {
		return &InvalidError{"loki_label", "loki_label is required"}
	}
	if i.ValueFormat != "" {
		if _, err := regexp.Compile(i.ValueFormat); err != nil {
			return &InvalidError{"value_format", "value_format must be a valid regular expression"}
		}
	}
	return nil
}

// Patch carries the fields an admin may change. nil means unchanged. type is immutable.
type Patch struct {
	Label       *string
	LokiLabel   *string
	ValueFormat *string
}

// Auditor records audit entries; the real implementation lives in package audit.
type Auditor interface {
	Record(ctx context.Context, actor, action, project, environment string, detail map[string]any) error
}

// Service applies the rules around a Store and writes audit entries.
type Service struct {
	store Store
	audit Auditor
}

func NewService(s Store, a Auditor) *Service { return &Service{store: s, audit: a} }

func (s *Service) List(ctx context.Context, project string) ([]Identifier, error) {
	return s.store.List(ctx, project)
}

func (s *Service) Create(ctx context.Context, actor, project string, i Identifier) (Identifier, error) {
	i.ID = ""
	if err := Validate(i); err != nil {
		return Identifier{}, err
	}
	out, err := s.store.Create(ctx, project, i)
	if err != nil {
		return Identifier{}, err
	}
	_ = s.audit.Record(ctx, actor, "identifier.create", project, "",
		map[string]any{"identifier_id": out.ID, "type": out.Type, "loki_label": out.LokiLabel})
	return out, nil
}

func (s *Service) Update(ctx context.Context, actor, project, id string, p Patch) (Identifier, error) {
	cur, err := s.store.Get(ctx, project, id)
	if err != nil {
		return Identifier{}, err
	}
	if p.Label != nil {
		cur.Label = *p.Label
	}
	if p.LokiLabel != nil {
		cur.LokiLabel = *p.LokiLabel
	}
	if p.ValueFormat != nil {
		cur.ValueFormat = *p.ValueFormat
	}
	if err := Validate(cur); err != nil {
		return Identifier{}, err
	}
	if err := s.store.Update(ctx, project, cur); err != nil {
		return Identifier{}, err
	}
	_ = s.audit.Record(ctx, actor, "identifier.update", project, "",
		map[string]any{"identifier_id": id, "type": cur.Type, "loki_label": cur.LokiLabel})
	return cur, nil
}

// MemStore is an in-memory Store for tests. Type is unique within a Project (as in the PG schema).
type MemStore struct {
	mu     sync.Mutex
	rows   map[string]Identifier
	projOf map[string]string
	n      int
}

func NewMemStore() *MemStore {
	return &MemStore{rows: map[string]Identifier{}, projOf: map[string]string{}}
}

func (m *MemStore) List(_ context.Context, project string) ([]Identifier, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Identifier{}
	for id, i := range m.rows {
		if m.projOf[id] == project {
			out = append(out, i)
		}
	}
	return out, nil
}

func (m *MemStore) Get(_ context.Context, project, id string) (Identifier, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i, ok := m.rows[id]; ok && m.projOf[id] == project {
		return i, nil
	}
	return Identifier{}, ErrNotFound
}

func (m *MemStore) Create(_ context.Context, project string, i Identifier) (Identifier, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, ex := range m.rows {
		if m.projOf[id] == project && ex.Type == i.Type {
			return Identifier{}, &InvalidError{"type", "an identifier with this type already exists"}
		}
	}
	m.n++
	i.ID = "id" + itoa(m.n)
	m.rows[i.ID], m.projOf[i.ID] = i, project
	return i, nil
}

func (m *MemStore) Update(_ context.Context, project string, i Identifier) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.projOf[i.ID] != project {
		return ErrNotFound
	}
	m.rows[i.ID] = i
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
