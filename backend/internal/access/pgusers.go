package access

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGUsers struct{ pool *pgxpool.Pool }

func NewPGUsers(p *pgxpool.Pool) *PGUsers { return &PGUsers{pool: p} }

func (s *PGUsers) ByUsername(ctx context.Context, name string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `SELECT id::text, username, password_hash, disabled FROM user_account WHERE username=$1`, name).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoUser
	}
	return u, err
}

func (s *PGUsers) Create(ctx context.Context, name, hash string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `INSERT INTO user_account(username, password_hash) VALUES ($1,$2)
		RETURNING id::text, username, password_hash, disabled`, name, hash).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Disabled)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return User{}, ErrUserExists
	}
	return u, err
}

func (s *PGUsers) List(ctx context.Context) ([]User, error) {
	rs, err := s.pool.Query(ctx, `SELECT id::text, username, disabled FROM user_account ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []User
	for rs.Next() {
		var u User
		if err := rs.Scan(&u.ID, &u.Username, &u.Disabled); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rs.Err()
}

func (s *PGUsers) SetDisabled(ctx context.Context, id string, disabled bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE user_account SET disabled=$2 WHERE id::text=$1`, id, disabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNoUser
	}
	if disabled {
		if _, err := tx.Exec(ctx, `DELETE FROM session WHERE user_id::text=$1`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *PGUsers) Count(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM user_account`).Scan(&n)
	return n, err
}

func (s *PGUsers) MarkSignin(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE user_account SET last_signin_at=now() WHERE id::text=$1`, id)
	return err
}

// PGGrantAdmin implements GrantAdmin.
type PGGrantAdmin struct{ pool *pgxpool.Pool }

func NewPGGrantAdmin(p *pgxpool.Pool) *PGGrantAdmin { return &PGGrantAdmin{pool: p} }

func table(k GrantKind) (string, error) {
	switch k {
	case GrantMembership:
		return "membership", nil
	case GrantUnmask:
		return "unmask_grant", nil
	}
	return "", ErrNoTarget
}

func (s *PGGrantAdmin) AddGrant(ctx context.Context, k GrantKind, user, project, env, by string) error {
	t, err := table(k)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO `+t+`(user_id, environment_id, granted_by)
		SELECT u.id, e.id, NULLIF($4,'')::uuid FROM user_account u, environment e JOIN project p ON p.id=e.project_id
		WHERE u.id::text=$1 AND p.code=$2 AND e.name=$3
		ON CONFLICT DO NOTHING`, user, project, env, by)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		_ = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_account u, environment e JOIN project p ON p.id=e.project_id
			WHERE u.id::text=$1 AND p.code=$2 AND e.name=$3)`, user, project, env).Scan(&exists)
		if !exists {
			return ErrNoTarget
		}
	}
	return nil
}

func (s *PGGrantAdmin) RemoveGrant(ctx context.Context, k GrantKind, user, project, env string) error {
	t, err := table(k)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM `+t+` WHERE user_id::text=$1 AND environment_id IN
		(SELECT e.id FROM environment e JOIN project p ON p.id=e.project_id WHERE p.code=$2 AND e.name=$3)`, user, project, env)
	return err
}

func (s *PGGrantAdmin) ProjectsFor(ctx context.Context, user string) ([]ProjectView, error) {
	rs, err := s.pool.Query(ctx, `SELECT p.code, p.name, e.name, e.state FROM membership m
		JOIN environment e ON e.id=m.environment_id JOIN project p ON p.id=e.project_id
		WHERE m.user_id::text=$1 ORDER BY p.code, e.name`, user)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	idx := map[string]int{}
	out := []ProjectView{}
	for rs.Next() {
		var code, name, env, state string
		if err := rs.Scan(&code, &name, &env, &state); err != nil {
			return nil, err
		}
		i, ok := idx[code]
		if !ok {
			i = len(out)
			idx[code] = i
			out = append(out, ProjectView{Code: code, Name: name, Environments: []EnvView{}})
		}
		out[i].Environments = append(out[i].Environments, EnvView{Name: env, State: state})
	}
	return out, rs.Err()
}
