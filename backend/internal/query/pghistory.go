package query

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PGHistory persists confirmed searches in the search_history table (migration 0003).
type PGHistory struct{ pool *pgxpool.Pool }

func NewPGHistory(p *pgxpool.Pool) *PGHistory { return &PGHistory{pool: p} }

func (s *PGHistory) Add(ctx context.Context, userID, project, environment, mode string, fs json.RawMessage) (Record, error) {
	if len(fs) == 0 {
		fs = json.RawMessage(`{}`)
	}
	var r Record
	err := s.pool.QueryRow(ctx, `INSERT INTO search_history(user_id, project_id, environment, mode, filter_set)
		SELECT $1::uuid, p.id, $3, $4, $5 FROM project p WHERE p.code=$2
		RETURNING id::text, filter_set, at`,
		userID, project, environment, mode, fs).Scan(&r.ID, &r.FilterSet, &r.At)
	return r, err
}

func (s *PGHistory) List(ctx context.Context, userID, project string) ([]Record, error) {
	rs, err := s.pool.Query(ctx, `SELECT sh.id::text, sh.filter_set, sh.at
		FROM search_history sh JOIN project p ON p.id=sh.project_id
		WHERE sh.user_id=$1::uuid AND p.code=$2 ORDER BY sh.at DESC`, userID, project)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []Record{}
	for rs.Next() {
		var r Record
		if err := rs.Scan(&r.ID, &r.FilterSet, &r.At); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
