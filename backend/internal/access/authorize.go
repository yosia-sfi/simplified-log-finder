// Package access holds local accounts, sessions and the single Authorize function (DD-17..DD-19).
package access

import (
	"context"
	"errors"
)

// Action is something a user asks to do.
type Action string

const (
	ActSearch        Action = "search"         // needs membership of the Environment
	ActUnmask        Action = "unmask"         // needs unmask_grant for the Environment (and membership)
	ActAdminAccess   Action = "admin.access"   // project_role access_admin: accounts, grants, bindings, masking, parser
	ActAdminBusiness Action = "admin.business" // project_role business_admin: dictionary, identifiers, view fields
	ActAdminUsers    Action = "admin.users"    // access_admin on any Project: accounts are global
	ActReadAudit     Action = "audit.read"     // global pm or system_architect
	ActReadMetrics   Action = "metrics.read"   // global pm
)

// Grants reads grants from the database on every call (no grants in session or cookie, Req 3.6).
type Grants interface {
	// Disabled reports whether the account is disabled or missing.
	Disabled(ctx context.Context, user string) (bool, error)
	HasMembership(ctx context.Context, user, project, environment string) (bool, error)
	HasUnmaskGrant(ctx context.Context, user, project, environment string) (bool, error)
	HasProjectRole(ctx context.Context, user, project, role string) (bool, error)
	HasGlobalRole(ctx context.Context, user, role string) (bool, error)
	HasAnyProjectRole(ctx context.Context, user, role string) (bool, error)
}

// ErrDenied is returned for every denial. It carries no detail about why (Req 3.4).
var ErrDenied = errors.New("access denied")

// Authorize is the only authorization function. Default deny.
func Authorize(ctx context.Context, g Grants, user string, action Action, project, environment string) error {
	if user == "" {
		return ErrDenied
	}
	dis, err := g.Disabled(ctx, user)
	if err != nil {
		return err
	}
	if dis {
		return ErrDenied
	}

	var ok bool
	switch action {
	case ActSearch:
		ok, err = g.HasMembership(ctx, user, project, environment)
	case ActUnmask:
		ok, err = g.HasMembership(ctx, user, project, environment)
		if err == nil && ok {
			ok, err = g.HasUnmaskGrant(ctx, user, project, environment)
		}
	case ActAdminAccess:
		ok, err = g.HasProjectRole(ctx, user, project, "access_admin")
	case ActAdminUsers:
		ok, err = g.HasAnyProjectRole(ctx, user, "access_admin")
	case ActAdminBusiness:
		ok, err = g.HasProjectRole(ctx, user, project, "business_admin")
	case ActReadAudit:
		ok, err = g.HasGlobalRole(ctx, user, "pm")
		if err == nil && !ok {
			ok, err = g.HasGlobalRole(ctx, user, "system_architect")
		}
	case ActReadMetrics:
		ok, err = g.HasGlobalRole(ctx, user, "pm")
	default:
		return ErrDenied
	}
	if err != nil {
		return err
	}
	if !ok {
		return ErrDenied
	}
	return nil
}
