// Command finder is the Simplified Log Finder service.
//
//	finder serve                              start the HTTP server (default)
//	finder migrate                            apply database migrations and exit
//	finder audit verify                       recompute the audit hash chain; exit 1 and name the first broken row
//	finder project add <code> <name> <env>... create a Project and its Environments (local setup)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yosia-sfi/simplified-log-finder/backend/internal/access"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/api"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/audit"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/binding"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/config"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/connector"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/db"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/identifier"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/logging"
	"github.com/yosia-sfi/simplified-log-finder/backend/internal/query"
	"github.com/yosia-sfi/simplified-log-finder/backend/migrations"
)

func main() {
	log := logging.New(os.Stdout, slog.LevelInfo)
	if err := run(os.Args[1:], log); err != nil {
		log.Error("fatal", "error", err.Error())
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func open(ctx context.Context, key string) (*pgxpool.Pool, error) {
	dsn := os.Getenv(key)
	if dsn == "" {
		return nil, fmt.Errorf("%s is not set", key)
	}
	return pgxpool.New(ctx, dsn)
}

// ownerDSNKey is used for migrations and admin commands. It falls back to the run-time URL for simple setups.
func ownerPool(ctx context.Context) (*pgxpool.Pool, error) {
	if os.Getenv("FINDER_MIGRATE_DATABASE_URL") != "" {
		return open(ctx, "FINDER_MIGRATE_DATABASE_URL")
	}
	return open(ctx, "FINDER_DATABASE_URL")
}

func run(args []string, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "migrate":
		pool, err := ownerPool(ctx)
		if err != nil {
			return err
		}
		defer pool.Close()
		applied, err := db.Migrate(ctx, pool, migrations.FS)
		if err != nil {
			return err
		}
		log.Info("migrations applied", "count", len(applied))
		return nil

	case "audit":
		if len(args) < 2 || args[1] != "verify" {
			return errors.New("usage: finder audit verify")
		}
		pool, err := ownerPool(ctx)
		if err != nil {
			return err
		}
		defer pool.Close()
		res, err := audit.New(audit.NewPGStore(pool)).Verify(ctx)
		if err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("audit chain BROKEN at seq %d: %s (%d rows checked)", res.FirstBad, res.BadReason, res.Rows)
		}
		fmt.Printf("audit chain OK (%d rows)\n", res.Rows)
		return nil

	case "project":
		if len(args) < 4 || args[1] != "add" {
			return errors.New("usage: finder project add <code> <name> <env>...")
		}
		pool, err := ownerPool(ctx)
		if err != nil {
			return err
		}
		defer pool.Close()
		return addProject(ctx, pool, args[2], args[3], args[4:])

	case "role":
		if len(args) != 5 || args[1] != "add" {
			return errors.New("usage: finder role add <username> <project|-> <access_admin|business_admin|pm|system_architect>")
		}
		pool, err := ownerPool(ctx)
		if err != nil {
			return err
		}
		defer pool.Close()
		return addRole(ctx, pool, args[2], args[3], args[4])

	case "serve":
		return serve(ctx, log)
	}
	return fmt.Errorf("unknown command %q (use serve, migrate, audit verify or project add)", cmd)
}

// addRole grants a Project role (access_admin, business_admin) or a global role (pm, system_architect).
// It is the way to make the first access admin; later roles can be added the same way. Audited.
func addRole(ctx context.Context, pool *pgxpool.Pool, username, project, role string) error {
	var uid string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM user_account WHERE username=$1`, username).Scan(&uid); err != nil {
		return fmt.Errorf("unknown user %q", username)
	}
	switch role {
	case "access_admin", "business_admin":
		if project == "-" {
			return errors.New("a Project role needs a project code")
		}
		tag, err := pool.Exec(ctx, `INSERT INTO project_role(user_id, project_id, role)
			SELECT $1::uuid, id, $3 FROM project WHERE code=$2 ON CONFLICT DO NOTHING`, uid, project, role)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("unknown project %q or role already held", project)
		}
	case "pm", "system_architect":
		if _, err := pool.Exec(ctx, `INSERT INTO global_role(user_id, role) VALUES ($1::uuid,$2) ON CONFLICT DO NOTHING`, uid, role); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown role %q", role)
	}
	proj := project
	if proj == "-" {
		proj = ""
	}
	if err := audit.New(audit.NewPGStore(pool)).Record(ctx, audit.Event{Action: "role.add", Project: proj,
		Detail: map[string]any{"user_id": uid, "role": role, "via": "cli"}}); err != nil {
		return err
	}
	fmt.Printf("role %s granted to %s\n", role, username)
	return nil
}

func addProject(ctx context.Context, pool *pgxpool.Pool, code, name string, envs []string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO project(code,name) VALUES ($1,$2) RETURNING id::text`, code, name).Scan(&id); err != nil {
		return err
	}
	for _, e := range envs {
		if _, err := tx.Exec(ctx, `INSERT INTO environment(project_id,name) VALUES ($1,$2)`, id, e); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("project %s created with environments %v (state not_available until a Source_Binding is approved)\n", code, envs)
	return nil
}

func serve(ctx context.Context, log *slog.Logger) error {
	if os.Getenv("FINDER_MIGRATE_DATABASE_URL") != "" {
		op, err := ownerPool(ctx)
		if err != nil {
			return err
		}
		if _, err := db.Migrate(ctx, op, migrations.FS); err != nil {
			op.Close()
			return err
		}
		op.Close()
	}
	pool, err := open(ctx, "FINDER_DATABASE_URL")
	if err != nil {
		return err
	}
	defer pool.Close()
	if os.Getenv("FINDER_MIGRATE_DATABASE_URL") == "" {
		if _, err := db.Migrate(ctx, pool, migrations.FS); err != nil {
			return err
		}
	}

	ap := access.DefaultArgon
	if v, err := strconv.Atoi(env("FINDER_ARGON_MEMORY_KIB", "")); err == nil && v > 0 {
		ap.MemoryKiB = uint32(v)
	}
	idle := 30 * time.Minute // session_idle_timeout default (N-014)
	if v, err := time.ParseDuration(env("FINDER_SESSION_IDLE_TIMEOUT", "")); err == nil && v > 0 {
		idle = v
	}
	failWait := 500 * time.Millisecond // signin_failure_delay (proposal)
	if v, err := time.ParseDuration(env("FINDER_SIGNIN_FAILURE_DELAY", "")); err == nil {
		failWait = v
	}

	users := access.NewPGUsers(pool)
	grants := access.NewPGGrants(pool)
	auditLog := audit.New(audit.NewPGStore(pool))

	// The real Loki connector arrives in Step 2. On the laptop phase FINDER_FAKE_SOURCE=1 wires a
	// fake Source with dummy lines; otherwise the search endpoint reports the Source as not
	// available (a clear error, never a crash).
	var searchSvc *query.Service
	if os.Getenv("FINDER_FAKE_SOURCE") == "1" {
		searchSvc = query.NewService(connector.NewFake(), query.DefaultCap)
		log.Info("search source", "fake", true)
	} else {
		// The real Loki connector is built from the enabled Source_Binding of each search. One
		// connector per binding is kept, so the concurrency limit is shared by all searches.
		pool := connector.NewLokiPool()
		searchSvc = query.NewServiceWithFactory(func(b query.SourceBinding, p query.Params) (connector.Connector, error) {
			l, err := pool.Get(connector.LokiConfig{Endpoint: b.Endpoint, AuthType: b.AuthType, SecretRef: b.SecretRef,
				Timeout: p.LokiTimeout, Concurrency: p.LokiConcurrency, Direction: p.LokiDirection})
			if err != nil {
				return nil, err
			}
			return l, nil
		}, query.DefaultCap)
	}

	deps := api.Deps{
		Users:             users,
		Sessions:          access.NewSessions(access.NewPGSessionStore(pool), grants, idle),
		Grants:            grants,
		GrantAdmin:        access.NewPGGrantAdmin(pool),
		Audit:             auditLog,
		Bindings:          api.NewBindingService(binding.NewPGStore(pool), auditLog),
		Identifiers:       api.NewIdentifierService(identifier.NewPGStore(pool), auditLog),
		Search:            searchSvc,
		History:           query.NewPGHistory(pool),
		Params:            api.NewConfigParams(config.NewPGStore(pool)),
		ArgonParams:       ap,
		CookieSecure:      env("FINDER_COOKIE_SECURE", "true") != "false",
		SigninFailureWait: failWait,
	}
	if err := bootstrapAdmin(ctx, log, deps); err != nil {
		return err
	}

	srv := api.New(log, pool)
	srv.Mount(deps)
	srv.ServeSPA(os.Getenv("FINDER_STATIC_DIR"))
	addr := env("FINDER_ADDR", ":8080")
	hs := &http.Server{Addr: addr, Handler: srv.Echo, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sd, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sd)
	}()
	log.Info("listening", "addr", addr)
	if err := hs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// bootstrapAdmin creates the first account once, when no accounts exist and both variables are set.
// It also grants access_admin on every existing Project so the first admin can work (local setup).
func bootstrapAdmin(ctx context.Context, log *slog.Logger, d api.Deps) error {
	name, pw := os.Getenv("FINDER_BOOTSTRAP_ADMIN_USER"), os.Getenv("FINDER_BOOTSTRAP_ADMIN_PASSWORD")
	if name == "" || pw == "" {
		return nil
	}
	n, err := d.Users.Count(ctx)
	if err != nil || n > 0 {
		return err
	}
	if len(pw) < 12 {
		return errors.New("FINDER_BOOTSTRAP_ADMIN_PASSWORD needs at least 12 characters")
	}
	h, err := access.HashPassword(pw, d.ArgonParams)
	if err != nil {
		return err
	}
	u, err := d.Users.Create(ctx, name, h)
	if err != nil {
		return err
	}
	if err := d.Audit.Record(ctx, audit.Event{Actor: u.ID, Action: "user.bootstrap", Detail: map[string]any{"user_id": u.ID}}); err != nil {
		return err
	}
	log.Info("first admin account created", "username_set", true)
	return nil
}
