package identifier

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore persists identifiers in the identifier_mapping table (migration 0003).
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(p *pgxpool.Pool) *PGStore { return &PGStore{pool: p} }

const selIdent = `SELECT im.id::text, im.type, im.label, im.loki_label, coalesce(im.value_format,'')
	FROM identifier_mapping im JOIN project p ON p.id=im.project_id `

func scanIdent(r pgx.Row) (Identifier, error) {
	var i Identifier
	err := r.Scan(&i.ID, &i.Type, &i.Label, &i.LokiLabel, &i.ValueFormat)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identifier{}, ErrNotFound
	}
	return i, err
}

func (s *PGStore) List(ctx context.Context, project string) ([]Identifier, error) {
	rs, err := s.pool.Query(ctx, selIdent+`WHERE p.code=$1 ORDER BY im.type`, project)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []Identifier{}
	for rs.Next() {
		i, err := scanIdent(rs)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rs.Err()
}

func (s *PGStore) Get(ctx context.Context, project, id string) (Identifier, error) {
	if !validUUID(id) {
		return Identifier{}, ErrNotFound
	}
	return scanIdent(s.pool.QueryRow(ctx, selIdent+`WHERE p.code=$1 AND im.id=$2::uuid`, project, id))
}

func (s *PGStore) Create(ctx context.Context, project string, i Identifier) (Identifier, error) {
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO identifier_mapping(project_id, type, label, loki_label, value_format)
		SELECT p.id, $2, $3, $4, $5 FROM project p WHERE p.code=$1 RETURNING id::text`,
		project, i.Type, i.Label, i.LokiLabel, i.ValueFormat).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identifier{}, &InvalidError{"project", "unknown Project"}
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return Identifier{}, &InvalidError{"type", "an identifier with this type already exists"}
	}
	if err != nil {
		return Identifier{}, err
	}
	return s.Get(ctx, project, id)
}

func (s *PGStore) Update(ctx context.Context, project string, i Identifier) error {
	if !validUUID(i.ID) {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `UPDATE identifier_mapping im SET label=$3, loki_label=$4, value_format=$5
		FROM project p WHERE im.project_id=p.id AND p.code=$1 AND im.id=$2::uuid`,
		project, i.ID, i.Label, i.LokiLabel, i.ValueFormat)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') && !(c >= 'A' && c <= 'F'):
			return false
		}
	}
	return true
}
