package query

import (
	"context"
	"encoding/json"
	"time"
)

// Params holds the per-Project search parameters from design's "Parameters and Proposed Defaults"
// table. Every value is a proposal to confirm in the C.1 Loki spike (DD-06); they are stored per
// Project in the config params document (config.KindParams) and fall back to the defaults below
// when a Project has none (Step 2 decision 3).
type Params struct {
	ExactWindow     time.Duration // exact_window: half-width around an exact time
	ApproxWindow    time.Duration // approx_window: half-width around an approximate/vague time
	MaxRange        time.Duration // max_range: a window may never be wider than this
	LokiRetention   time.Duration // loki_retention: 0 means unknown (V-07); when known, MaxRange never exceeds it
	ResultCap       int           // result_cap: lines shown; the connector is asked for cap+1
	LokiTimeout     time.Duration // loki_timeout
	LokiConcurrency int           // loki_concurrency: enforced by the real connector (Step 3); the fake stands in with ErrBusy
	LokiDirection   string        // loki_direction: "backward" (newest first), confirm in spike
}

// MaxWindowHours is the proposed max_range in hours (design: 24 h, never beyond loki_retention).
const MaxWindowHours = 24

// DefaultParams returns the proposed defaults from the design table. Values remain proposals,
// confirmable in the Loki spike.
func DefaultParams() Params {
	return Params{
		ExactWindow:     5 * time.Minute,
		ApproxWindow:    30 * time.Minute,
		MaxRange:        MaxWindowHours * time.Hour,
		LokiRetention:   0, // unknown until V-07
		ResultCap:       DefaultCap,
		LokiTimeout:     30 * time.Second,
		LokiConcurrency: 2,
		LokiDirection:   "backward",
	}
}

// effectiveMaxRange is MaxRange, but never beyond a known loki_retention (design: "max_range never
// exceeds loki_retention", V-07).
func (p Params) effectiveMaxRange() time.Duration {
	if p.LokiRetention > 0 && p.LokiRetention < p.MaxRange {
		return p.LokiRetention
	}
	return p.MaxRange
}

// paramsDoc is the on-disk shape of the config params document. Durations are Go duration strings
// (e.g. "5m", "24h"); any omitted field keeps its default. Only the Step 2 parameters are read;
// unknown keys are ignored.
type paramsDoc struct {
	ExactWindow     *string `json:"exact_window"`
	ApproxWindow    *string `json:"approx_window"`
	MaxRange        *string `json:"max_range"`
	LokiRetention   *string `json:"loki_retention"`
	ResultCap       *int    `json:"result_cap"`
	LokiTimeout     *string `json:"loki_timeout"`
	LokiConcurrency *int    `json:"loki_concurrency"`
	LokiDirection   *string `json:"loki_direction"`
}

// ParseParams merges a stored params document onto the proposed defaults. A field that is absent or
// unparseable keeps its default, so a partial or malformed document degrades to proposals rather
// than failing a search.
func ParseParams(doc json.RawMessage) Params {
	p := DefaultParams()
	if len(doc) == 0 {
		return p
	}
	var d paramsDoc
	if json.Unmarshal(doc, &d) != nil {
		return p
	}
	dur := func(s *string, cur time.Duration) time.Duration {
		if s == nil {
			return cur
		}
		if v, err := time.ParseDuration(*s); err == nil && v > 0 {
			return v
		}
		return cur
	}
	p.ExactWindow = dur(d.ExactWindow, p.ExactWindow)
	p.ApproxWindow = dur(d.ApproxWindow, p.ApproxWindow)
	p.MaxRange = dur(d.MaxRange, p.MaxRange)
	p.LokiRetention = dur(d.LokiRetention, p.LokiRetention)
	p.LokiTimeout = dur(d.LokiTimeout, p.LokiTimeout)
	if d.ResultCap != nil && *d.ResultCap > 0 {
		p.ResultCap = *d.ResultCap
	}
	if d.LokiConcurrency != nil && *d.LokiConcurrency > 0 {
		p.LokiConcurrency = *d.LokiConcurrency
	}
	if d.LokiDirection != nil && (*d.LokiDirection == "backward" || *d.LokiDirection == "forward") {
		p.LokiDirection = *d.LokiDirection
	}
	return p
}

// ParamsProvider resolves the per-Project parameters. The handler uses DefaultParams when no
// provider is wired (the laptop phase or tests).
type ParamsProvider interface {
	ParamsFor(ctx context.Context, project string) Params
}
