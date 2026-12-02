package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// advisoryKey serializes appends so the chain stays linear (DD-16).
const advisoryKey int64 = 7_351_001

// PGStore keeps the chain in audit_event. The application role has INSERT and SELECT only (migration 0002).
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(p *pgxpool.Pool) *PGStore { return &PGStore{pool: p} }

func (s *PGStore) Append(ctx context.Context, r Row) (Row, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Row{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, advisoryKey); err != nil {
		return Row{}, err
	}
	var seq int64
	var prev []byte
	err = tx.QueryRow(ctx, `SELECT seq, row_hash FROM audit_event ORDER BY seq DESC LIMIT 1`).Scan(&seq, &prev)
	if err != nil { // no rows: first entry
		seq, prev = 0, GenesisHash
	}
	r.Seq = seq + 1
	r.PrevHash = prev
	r.At = r.At.UTC().Truncate(time.Microsecond) // PostgreSQL timestamptz precision, so the hash re-verifies
	r.RowHash = Hash(r)

	_, err = tx.Exec(ctx, `INSERT INTO audit_event(seq, at, actor, action, project_id, environment, detail_masked, prev_hash, row_hash)
		VALUES ($1,$2, NULLIF($3,'')::uuid, $4, (SELECT id FROM project WHERE code=NULLIF($5,'')), NULLIF($6,''), $7, $8, $9)`,
		r.Seq, r.At, r.Actor, r.Action, r.Project, r.Environment, []byte(r.Detail), r.PrevHash, r.RowHash)
	if err != nil {
		return Row{}, err
	}
	return r, tx.Commit(ctx)
}

func (s *PGStore) All(ctx context.Context) ([]Row, error) {
	rs, err := s.pool.Query(ctx, `SELECT a.seq, a.at, coalesce(a.actor::text,''), a.action, coalesce(p.code,''),
		coalesce(a.environment,''), a.detail_masked, a.prev_hash, a.row_hash
		FROM audit_event a LEFT JOIN project p ON p.id=a.project_id ORDER BY a.seq`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []Row
	for rs.Next() {
		var r Row
		var d []byte
		if err := rs.Scan(&r.Seq, &r.At, &r.Actor, &r.Action, &r.Project, &r.Environment, &d, &r.PrevHash, &r.RowHash); err != nil {
			return nil, err
		}
		r.Detail = json.RawMessage(d)
		r.At = r.At.UTC()
		out = append(out, r)
	}
	return out, rs.Err()
}
