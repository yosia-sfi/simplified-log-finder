package access

import (
	"context"
	"errors"
)

// User is an account row. PasswordHash is never serialized to clients.
type User struct {
	ID           string
	Username     string
	PasswordHash string
	Disabled     bool
}

var (
	ErrNoUser     = errors.New("no such user")
	ErrUserExists = errors.New("username already exists")
	ErrNoTarget   = errors.New("unknown project, environment or user")
)

// UserStore manages accounts (Req 1, 2).
type UserStore interface {
	ByUsername(ctx context.Context, username string) (User, error)
	Create(ctx context.Context, username, passwordHash string) (User, error)
	List(ctx context.Context) ([]User, error)
	// SetDisabled changes the flag and, when disabling, deletes the user's sessions in the same transaction (Req 2.2).
	SetDisabled(ctx context.Context, id string, disabled bool) error
	Count(ctx context.Context) (int, error)
	MarkSignin(ctx context.Context, id string) error
}

// GrantKind is a kind of grant an access admin manages.
type GrantKind string

const (
	GrantMembership GrantKind = "membership"
	GrantUnmask     GrantKind = "unmask"
)

// EnvView is an Environment as shown to a user.
type EnvView struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// ProjectView is a Project with the Environments a user may use.
type ProjectView struct {
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Environments []EnvView `json:"environments"`
}

// GrantAdmin changes and lists grants.
type GrantAdmin interface {
	AddGrant(ctx context.Context, kind GrantKind, userID, project, environment, by string) error
	RemoveGrant(ctx context.Context, kind GrantKind, userID, project, environment string) error
	// ProjectsFor lists the Projects and Environments the user holds membership for (Req 3.1).
	ProjectsFor(ctx context.Context, userID string) ([]ProjectView, error)
}
