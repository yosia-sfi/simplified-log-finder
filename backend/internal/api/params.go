package api

import (
	"context"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/config"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/query"
)

// configParams reads the per-Project search parameters from the config params document
// (config.KindParams), falling back to the proposed defaults when a Project has none stored
// (Step 2 decision 3; design "Parameters and Proposed Defaults"). Values remain proposals,
// confirmable in the Loki spike.
type configParams struct{ store config.Store }

// NewConfigParams wraps a config.Store as a query.ParamsProvider. The store is read-only here, so
// no auditor is needed.
func NewConfigParams(store config.Store) query.ParamsProvider { return configParams{store} }

func (c configParams) ParamsFor(ctx context.Context, project string) query.Params {
	v, err := c.store.Active(ctx, project, config.KindParams)
	if err != nil {
		return query.DefaultParams()
	}
	return query.ParseParams(v.Body)
}
