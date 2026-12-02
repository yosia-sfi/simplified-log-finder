package binding

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(p *pgxpool.Pool) *PGStore { return &PGStore{pool: p} }

const sel = `SELECT b.id::text, e.name, b.kind, b.endpoint, b.auth_type, coalesce(b.secret_ref,''), b.selectors, b.limits,
	coalesce(b.approved_by_devops::text,''), coalesce(b.approved_by_lead,''), b.approved_at, b.enabled
	FROM source_binding b JOIN environment e ON e.id=b.environment_id JOIN project p ON p.id=e.project_id `

func scanRow(r pgx.Row) (Binding, error) {
	var b Binding
	var sels, lims []byte
	err := r.Scan(&b.ID, &b.Environment, &b.Kind, &b.Endpoint, &b.AuthType, &b.SecretRef, &sels, &lims,
		&b.ApprovedDevOps, &b.ApprovedLead, &b.ApprovedAt, &b.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return Binding{}, ErrNotFound
	}
	b.Selectors, b.Limits = sels, lims
	return b, err
}

func (s *PGStore) List(ctx context.Context, project string) ([]Binding, error) {
	rs, err := s.pool.Query(ctx, sel+`WHERE p.code=$1 ORDER BY e.name, b.kind`, project)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []Binding{}
	for rs.Next() {
		b, err := scanRow(rs)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rs.Err()
}

func (s *PGStore) Get(ctx context.Context, project, id string) (Binding, error) {
	var b Binding
	var err error
	if !validUUID(id) {
		return Binding{}, ErrNotFound
	}
	b, err = scanRow(s.pool.QueryRow(ctx, sel+`WHERE p.code=$1 AND b.id=$2::uuid`, project, id))
	return b, err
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

func nz(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte(`{}`)
	}
	return raw
}

func (s *PGStore) Create(ctx context.Context, project string, b Binding) (Binding, error) {
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO source_binding(environment_id, kind, endpoint, auth_type, secret_ref, selectors, limits)
		SELECT e.id, $3, $4, $5, NULLIF($6,''), $7, $8 FROM environment e JOIN project p ON p.id=e.project_id
		WHERE p.code=$1 AND e.name=$2 RETURNING id::text`,
		project, b.Environment, b.Kind, b.Endpoint, b.AuthType, b.SecretRef, nz(b.Selectors), nz(b.Limits)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Binding{}, wrap("unknown Environment")
	}
	if err != nil {
		return Binding{}, err
	}
	return s.Get(ctx, project, id)
}

func (s *PGStore) Update(ctx context.Context, project string, b Binding) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var envID string
	err = tx.QueryRow(ctx, `UPDATE source_binding sb SET endpoint=$3, auth_type=$4, secret_ref=NULLIF($5,''), selectors=$6, limits=$7,
		approved_by_devops=NULLIF($8,'')::uuid, approved_by_lead=NULLIF($9,''), approved_at=$10, enabled=$11
		FROM environment e JOIN project p ON p.id=e.project_id
		WHERE sb.id=$2::uuid AND sb.environment_id=e.id AND p.code=$1 RETURNING e.id::text`,
		project, b.ID, b.Endpoint, b.AuthType, b.SecretRef, nz(b.Selectors), nz(b.Limits),
		b.ApprovedDevOps, b.ApprovedLead, b.ApprovedAt, b.Enabled).Scan(&envID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && (pe.Code == "23503" || pe.Code == "22P02") {
		return wrap("approver account does not exist")
	}
	if err != nil {
		return err
	}
	// The Environment is available when at least one enabled binding exists (Req 5.6).
	if _, err := tx.Exec(ctx, `UPDATE environment SET state = CASE WHEN EXISTS
		(SELECT 1 FROM source_binding WHERE environment_id=$1::uuid AND enabled) THEN 'available' ELSE 'not_available' END
		WHERE id=$1::uuid`, envID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
