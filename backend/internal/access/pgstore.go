package access

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGGrants reads grants from PostgreSQL on every call. Users are addressed by id (uuid text);
// projects by code; environments by name.
type PGGrants struct{ pool *pgxpool.Pool }

func NewPGGrants(p *pgxpool.Pool) *PGGrants { return &PGGrants{pool: p} }

func (g *PGGrants) exists(ctx context.Context, q string, args ...any) (bool, error) {
	var ok bool
	err := g.pool.QueryRow(ctx, `SELECT EXISTS (`+q+`)`, args...).Scan(&ok)
	return ok, err
}

// Disabled is true for a disabled or missing account.
func (g *PGGrants) Disabled(ctx context.Context, user string) (bool, error) {
	var dis bool
	err := g.pool.QueryRow(ctx, `SELECT disabled FROM user_account WHERE id::text=$1`, user).Scan(&dis)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return dis, err
}

func (g *PGGrants) HasMembership(ctx context.Context, user, project, env string) (bool, error) {
	return g.exists(ctx, `SELECT 1 FROM membership m
		JOIN environment e ON e.id=m.environment_id JOIN project p ON p.id=e.project_id
		WHERE m.user_id::text=$1 AND p.code=$2 AND e.name=$3`, user, project, env)
}

func (g *PGGrants) HasUnmaskGrant(ctx context.Context, user, project, env string) (bool, error) {
	return g.exists(ctx, `SELECT 1 FROM unmask_grant m
		JOIN environment e ON e.id=m.environment_id JOIN project p ON p.id=e.project_id
		WHERE m.user_id::text=$1 AND p.code=$2 AND e.name=$3`, user, project, env)
}

func (g *PGGrants) HasProjectRole(ctx context.Context, user, project, role string) (bool, error) {
	return g.exists(ctx, `SELECT 1 FROM project_role r JOIN project p ON p.id=r.project_id
		WHERE r.user_id::text=$1 AND p.code=$2 AND r.role=$3`, user, project, role)
}

func (g *PGGrants) HasAnyProjectRole(ctx context.Context, user, role string) (bool, error) {
	return g.exists(ctx, `SELECT 1 FROM project_role WHERE user_id::text=$1 AND role=$2`, user, role)
}

func (g *PGGrants) HasGlobalRole(ctx context.Context, user, role string) (bool, error) {
	return g.exists(ctx, `SELECT 1 FROM global_role WHERE user_id::text=$1 AND role=$2`, user, role)
}

// PGSessionStore keeps sessions in the session table.
type PGSessionStore struct{ pool *pgxpool.Pool }

func NewPGSessionStore(p *pgxpool.Pool) *PGSessionStore { return &PGSessionStore{pool: p} }

func (s *PGSessionStore) Insert(ctx context.Context, x Session) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO session(id,user_id,csrf_token,created_at,last_seen_at) VALUES ($1,$2,$3,$4,$5)`,
		x.ID, x.UserID, x.CSRF, x.CreatedAt, x.LastSeen)
	return err
}

func (s *PGSessionStore) Get(ctx context.Context, id string) (Session, error) {
	var x Session
	err := s.pool.QueryRow(ctx, `SELECT id,user_id::text,csrf_token,created_at,last_seen_at FROM session WHERE id=$1`, id).
		Scan(&x.ID, &x.UserID, &x.CSRF, &x.CreatedAt, &x.LastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	return x, err
}

func (s *PGSessionStore) Touch(ctx context.Context, id string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE session SET last_seen_at=$2 WHERE id=$1`, id, at)
	return err
}

func (s *PGSessionStore) Delete(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM session WHERE id=$1`, id)
	return err
}

func (s *PGSessionStore) DeleteByUser(ctx context.Context, user string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM session WHERE user_id::text=$1`, user)
	return err
}
