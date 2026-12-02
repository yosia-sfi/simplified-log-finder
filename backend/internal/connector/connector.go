// Package connector defines the one interface every log source implements (Req 31.5).
// Implementations (loki, db) arrive in later waves. Connectors are read-only (Req 4).
package connector

import (
	"context"
	"time"
)

// Query is a validated, already-bounded request for one Source. Query building and
// binding injection live in package query; a connector never accepts raw user text.
type Query struct {
	Environment string
	From, To    time.Time
	Selectors   map[string]string // binding selectors injected by the query builder
	Expression  string            // rendered, escaped template output
	Limit       int
}

// Line is one log line as returned by a Source, before parsing and masking.
type Line struct {
	Time   time.Time
	Labels map[string]string
	Raw    string
}

// Result is the outcome of a query.
type Result struct {
	Lines         []Line
	MoreAvailable bool
	Partial       bool
}

// Connector reads from one Source.
type Connector interface {
	// Kind is the Source kind, for example "loki".
	Kind() string
	// Query runs a bounded read-only query. It honors ctx for timeouts and cancellation.
	Query(ctx context.Context, q Query) (Result, error)
	// Health reports whether the Source is reachable, for outage records (Req 29.3).
	Health(ctx context.Context) error
}
