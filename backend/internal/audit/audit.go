// Package audit implements the append-only Audit_Log with a SHA-256 hash chain (DD-16, Req 26).
package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// Row is one stored audit entry.
type Row struct {
	Seq         int64
	At          time.Time
	Actor       string
	Action      string
	Project     string
	Environment string
	Detail      json.RawMessage // already masked by the caller
	PrevHash    []byte
	RowHash     []byte
}

// canonical is the hashed form: every field except RowHash, in fixed key order.
type canonical struct {
	Seq         int64           `json:"seq"`
	At          string          `json:"at"`
	Actor       string          `json:"actor"`
	Action      string          `json:"action"`
	Project     string          `json:"project"`
	Environment string          `json:"environment"`
	Detail      json.RawMessage `json:"detail"`
	PrevHash    []byte          `json:"prev_hash"`
}

// Hash returns SHA-256(prev_hash || canonical_json(row without row_hash)).
func Hash(r Row) []byte {
	detail := r.Detail
	if len(detail) == 0 {
		detail = json.RawMessage(`{}`)
	}
	b, _ := json.Marshal(canonical{
		Seq: r.Seq, At: r.At.UTC().Format(time.RFC3339Nano), Actor: r.Actor, Action: r.Action,
		Project: r.Project, Environment: r.Environment, Detail: canonicalJSON(detail), PrevHash: r.PrevHash,
	})
	h := sha256.New()
	h.Write(r.PrevHash)
	h.Write(b)
	return h.Sum(nil)
}

// canonicalJSON re-encodes JSON with sorted keys and no insignificant whitespace, so the hash
// survives a round trip through PostgreSQL jsonb, which reorders keys and changes spacing.
func canonicalJSON(in json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(in))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return in
	}
	out, err := json.Marshal(v)
	if err != nil {
		return in
	}
	return out
}

// GenesisHash is the prev_hash of the first row.
var GenesisHash = make([]byte, 32)

// VerifyResult reports the outcome of a chain check.
type VerifyResult struct {
	OK        bool
	Rows      int
	FirstBad  int64 // Seq of the first broken row; 0 when OK
	BadReason string
}

// Verify recomputes the chain over rows ordered by Seq and reports the first broken row.
func Verify(rows []Row) VerifyResult {
	prev := GenesisHash
	for i, r := range rows {
		if !bytes.Equal(r.PrevHash, prev) {
			return VerifyResult{Rows: len(rows), FirstBad: r.Seq, BadReason: "prev_hash does not match the previous row"}
		}
		if !bytes.Equal(r.RowHash, Hash(r)) {
			return VerifyResult{Rows: len(rows), FirstBad: r.Seq, BadReason: "row_hash does not match the row content"}
		}
		if i > 0 && r.Seq <= rows[i-1].Seq {
			return VerifyResult{Rows: len(rows), FirstBad: r.Seq, BadReason: "sequence is not increasing"}
		}
		prev = r.RowHash
	}
	return VerifyResult{OK: true, Rows: len(rows)}
}

// Store is append-only. Implementations must serialize Append (advisory lock in PostgreSQL).
type Store interface {
	// Append assigns Seq, links PrevHash to the last row, sets RowHash and stores the row.
	Append(ctx context.Context, r Row) (Row, error)
	// All returns every row ordered by Seq.
	All(ctx context.Context) ([]Row, error)
}

// Event is what callers record.
type Event struct {
	Actor       string
	Action      string
	Project     string
	Environment string
	Detail      map[string]any // the caller masks values before passing them (Req 26.1)
}

// Log records events and verifies the chain.
type Log struct {
	store Store
	now   func() time.Time
}

func New(s Store) *Log { return &Log{store: s, now: time.Now} }

var ErrEmptyAction = errors.New("audit action is required")

func (l *Log) Record(ctx context.Context, e Event) error {
	if e.Action == "" {
		return ErrEmptyAction
	}
	detail, err := json.Marshal(e.Detail)
	if err != nil {
		return err
	}
	if e.Detail == nil {
		detail = []byte(`{}`)
	}
	_, err = l.store.Append(ctx, Row{
		At: l.now().UTC(), Actor: e.Actor, Action: e.Action,
		Project: e.Project, Environment: e.Environment, Detail: detail,
	})
	return err
}

// Rows returns every entry in order, for the Audit_Log reader.
func (l *Log) Rows(ctx context.Context) ([]Row, error) { return l.store.All(ctx) }

// Verify checks the whole chain.
func (l *Log) Verify(ctx context.Context) (VerifyResult, error) {
	rows, err := l.store.All(ctx)
	if err != nil {
		return VerifyResult{}, err
	}
	return Verify(rows), nil
}

// MemStore is an in-memory Store for tests. Rows can be edited through Rows() to simulate tampering.
type MemStore struct {
	mu   sync.Mutex
	rows []Row
}

func NewMemStore() *MemStore { return &MemStore{} }

func (m *MemStore) Append(_ context.Context, r Row) (Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.Seq = int64(len(m.rows) + 1)
	r.PrevHash = GenesisHash
	if n := len(m.rows); n > 0 {
		r.PrevHash = m.rows[n-1].RowHash
	}
	r.RowHash = Hash(r)
	m.rows = append(m.rows, r)
	return r, nil
}

func (m *MemStore) All(_ context.Context) ([]Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Row(nil), m.rows...), nil
}

// Rows returns the live slice for tamper tests.
func (m *MemStore) Rows() []Row { return m.rows }
