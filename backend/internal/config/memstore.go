package config

import (
	"context"
	"sync"
)

// MemStore is an in-memory Store used by tests.
type MemStore struct {
	mu   sync.Mutex
	rows []Version
}

func NewMemStore() *MemStore { return &MemStore{} }

func (m *MemStore) find(project string, kind Kind, pick func(Version) bool) (Version, bool) {
	var best Version
	found := false
	for _, v := range m.rows {
		if v.Project == project && v.Kind == kind && pick(v) {
			if !found || v.Number > best.Number {
				best, found = v, true
			}
		}
	}
	return best, found
}

func (m *MemStore) Latest(_ context.Context, p string, k Kind) (Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.find(p, k, func(Version) bool { return true }); ok {
		return v, nil
	}
	return Version{}, ErrNoVersion
}

func (m *MemStore) Active(_ context.Context, p string, k Kind) (Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.find(p, k, func(v Version) bool { return v.Active }); ok {
		return v, nil
	}
	return Version{}, ErrNoVersion
}

func (m *MemStore) Get(_ context.Context, p string, k Kind, n int) (Version, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.find(p, k, func(v Version) bool { return v.Number == n }); ok {
		return v, nil
	}
	return Version{}, ErrNoVersion
}

func (m *MemStore) Insert(_ context.Context, v Version) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v.Active {
		m.deactivate(v.Project, v.Kind)
	}
	m.rows = append(m.rows, v)
	return nil
}

func (m *MemStore) deactivate(p string, k Kind) {
	for i := range m.rows {
		if m.rows[i].Project == p && m.rows[i].Kind == k {
			m.rows[i].Active = false
		}
	}
}

func (m *MemStore) Activate(_ context.Context, p string, k Kind, n int, reviewedBy string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := -1
	for i := range m.rows {
		if m.rows[i].Project == p && m.rows[i].Kind == k && m.rows[i].Number == n {
			idx = i
		}
	}
	if idx < 0 {
		return ErrNoVersion
	}
	m.deactivate(p, k)
	m.rows[idx].Active = true
	m.rows[idx].ReviewedBy = reviewedBy
	return nil
}
