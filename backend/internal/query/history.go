package query

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"
)

// Record is one entry in a user's own Search_History (contract A3). FilterSet holds the Filter_Set
// as recorded; masking of its values is Wave 3, so in Step 1 it is stored and returned as given.
type Record struct {
	ID        string
	FilterSet json.RawMessage
	At        time.Time
}

// HistoryStore records confirmed searches and returns a user's own searches, newest first (D5).
type HistoryStore interface {
	Add(ctx context.Context, userID, project, environment, mode string, filterSet json.RawMessage) (Record, error)
	List(ctx context.Context, userID, project string) ([]Record, error)
}

// MemHistory is an in-memory HistoryStore for tests.
type MemHistory struct {
	mu   sync.Mutex
	rows []memRow
	n    int
	now  func() time.Time
}

type memRow struct {
	Record
	userID  string
	project string
}

func NewMemHistory() *MemHistory { return &MemHistory{now: time.Now} }

func (m *MemHistory) Add(_ context.Context, userID, project, _, _ string, fs json.RawMessage) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n++
	stored := append(json.RawMessage(nil), fs...)
	r := Record{ID: "s" + itoa(m.n), FilterSet: stored, At: m.now().UTC()}
	m.rows = append(m.rows, memRow{Record: r, userID: userID, project: project})
	return r, nil
}

func (m *MemHistory) List(_ context.Context, userID, project string) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Record{}
	for _, row := range m.rows {
		if row.userID == userID && row.project == project {
			out = append(out, row.Record)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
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
