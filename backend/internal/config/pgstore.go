package config

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore stores versions in the config_version table.
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

const cols = `p.code, c.kind, c.version, c.body, c.author::text, coalesce(c.reviewed_by::text,''), c.active, c.created_at`
const from = ` FROM config_version c JOIN project p ON p.id = c.project_id `

func scan(row pgx.Row) (Version, error) {
	var v Version
	var kind string
	err := row.Scan(&v.Project, &kind, &v.Number, &v.Body, &v.Author, &v.ReviewedBy, &v.Active, &v.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return Version{}, ErrNoVersion
	}
	v.Kind = Kind(kind)
	return v, err
}

func (s *PGStore) Latest(ctx context.Context, project string, kind Kind) (Version, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+from+`WHERE p.code=$1 AND c.kind=$2 ORDER BY c.version DESC LIMIT 1`, project, string(kind)))
}

func (s *PGStore) Active(ctx context.Context, project string, kind Kind) (Version, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+from+`WHERE p.code=$1 AND c.kind=$2 AND c.active`, project, string(kind)))
}

func (s *PGStore) Get(ctx context.Context, project string, kind Kind, n int) (Version, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+cols+from+`WHERE p.code=$1 AND c.kind=$2 AND c.version=$3`, project, string(kind), n))
}

func (s *PGStore) Insert(ctx context.Context, v Version) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if v.Active {
		if _, err := tx.Exec(ctx, `UPDATE config_version SET active=false
			WHERE kind=$2 AND project_id=(SELECT id FROM project WHERE code=$1)`, v.Project, string(v.Kind)); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO config_version(project_id, kind, version, body, author, active)
		SELECT id, $2, $3, $4, $5, $6 FROM project WHERE code=$1`,
		v.Project, string(v.Kind), v.Number, []byte(v.Body), v.Author, v.Active); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) Activate(ctx context.Context, project string, kind Kind, n int, reviewedBy string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `UPDATE config_version SET active=false
		WHERE kind=$2 AND project_id=(SELECT id FROM project WHERE code=$1)`, project, string(kind)); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE config_version SET active=true, reviewed_by=$4
		WHERE kind=$2 AND version=$3 AND project_id=(SELECT id FROM project WHERE code=$1)`,
		project, string(kind), n, reviewedBy)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNoVersion
	}
	return tx.Commit(ctx)
}
