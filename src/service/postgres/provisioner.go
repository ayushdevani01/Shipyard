package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultAdminURL = "postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable"

// DefaultConnectionLimit is applied to both the project role and database
// as a noisy-neighbor guard (CONNECTION LIMIT on ROLE and DATABASE).
const DefaultConnectionLimit = 10

// DefaultStatementTimeout is the per-database statement_timeout in milliseconds
// (Postgres accepts an integer string as ms).
const DefaultStatementTimeout = "5000"

// AdminURL returns the admin connection URL used by [NewProvisioner].
// Uses POSTGRES_ADMIN_URL when set; otherwise the local default shipyard DSN.
// It intentionally does not fall back to DATABASE_URL (that name is the
// per-project app inject key and must not be treated as a superuser DSN).
func AdminURL() string {
	if v := os.Getenv("POSTGRES_ADMIN_URL"); v != "" {
		return v
	}
	return defaultAdminURL
}

// Admin is the real Postgres [Provisioner]. It connects with an admin DSN and
// creates per-project LOGIN roles (p_<SafeID>) and databases (db_<SafeID>)
// with connection limits and statement_timeout guards. SafeID is lowercased
// alphanumeric so unquoted DSN role/db names match Postgres folding.
type Admin struct {
	adminURL string
	pool     *pgxpool.Pool
	harden   sync.Once
}

// NewProvisioner returns an [Admin] connected to adminURL.
// If adminURL is empty, [AdminURL] is used.
func NewProvisioner(adminURL string) (*Admin, error) {
	if adminURL == "" {
		adminURL = AdminURL()
	}
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse admin url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect admin: %w", err)
	}
	return &Admin{adminURL: adminURL, pool: pool}, nil
}

func (a *Admin) Ping(ctx context.Context) error {
	return a.pool.Ping(ctx)
}

func (a *Admin) Close() {
	a.pool.Close()
}

func (a *Admin) Provision(ctx context.Context, projectID string) (string, error) {
	safe := SafeID(projectID)
	if safe == "" {
		return "", fmt.Errorf("postgres: empty project id after sanitization")
	}
	roleName := "p_" + safe
	dbName := "db_" + safe

	a.harden.Do(func() { a.hardenAdminDB(ctx) })

	password, err := randomPassword(16)
	if err != nil {
		return "", err
	}

	// CREATE ROLE and DATABASE must run outside a transaction.
	// Role: LOGIN + password only (explicitly no SUPERUSER/CREATEDB/CREATEROLE).
	// Connection limit guards noisy neighbors.
	if _, err := a.pool.Exec(ctx,
		fmt.Sprintf(
			"CREATE ROLE %s WITH LOGIN PASSWORD %s NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION CONNECTION LIMIT %d",
			quoteIdent(roleName), quoteLiteral(password), DefaultConnectionLimit,
		),
	); err != nil {
		return "", fmt.Errorf("postgres: create role: %w", err)
	}

	// Pristine DB via template0; owner is the project role; connection limit matches role.
	if _, err := a.pool.Exec(ctx,
		fmt.Sprintf(
			"CREATE DATABASE %s OWNER %s TEMPLATE template0 CONNECTION LIMIT %d",
			quoteIdent(dbName), quoteIdent(roleName), DefaultConnectionLimit,
		),
	); err != nil {
		_, _ = a.pool.Exec(ctx, fmt.Sprintf("DROP ROLE IF EXISTS %s", quoteIdent(roleName)))
		return "", fmt.Errorf("postgres: create database: %w", err)
	}

	if _, err := a.pool.Exec(ctx,
		fmt.Sprintf("GRANT ALL PRIVILEGES ON DATABASE %s TO %s", quoteIdent(dbName), quoteIdent(roleName)),
	); err != nil {
		_ = a.dropResources(ctx, dbName, roleName)
		return "", fmt.Errorf("postgres: grant: %w", err)
	}

	// Strip default PUBLIC CONNECT so other project roles cannot open this DB.
	if _, err := a.pool.Exec(ctx,
		fmt.Sprintf("REVOKE ALL ON DATABASE %s FROM PUBLIC", quoteIdent(dbName)),
	); err != nil {
		_ = a.dropResources(ctx, dbName, roleName)
		return "", fmt.Errorf("postgres: revoke public: %w", err)
	}

	if adminDB := databaseNameFromURL(a.adminURL); adminDB != "" && adminDB != dbName {
		// Best-effort: block explicit CONNECT; PUBLIC on the admin DB may still allow it.
		_, _ = a.pool.Exec(ctx,
			fmt.Sprintf("REVOKE CONNECT ON DATABASE %s FROM %s", quoteIdent(adminDB), quoteIdent(roleName)),
		)
	}

	if _, err := a.pool.Exec(ctx,
		fmt.Sprintf(
			"ALTER DATABASE %s SET statement_timeout = %s",
			quoteIdent(dbName), quoteLiteral(DefaultStatementTimeout),
		),
	); err != nil {
		_ = a.dropResources(ctx, dbName, roleName)
		return "", fmt.Errorf("postgres: set statement_timeout: %w", err)
	}

	return buildProjectDSN(a.adminURL, roleName, password, dbName)
}

func (a *Admin) Drop(ctx context.Context, projectID string) error {
	safe := SafeID(projectID)
	if safe == "" {
		return fmt.Errorf("postgres: empty project id after sanitization")
	}
	return a.dropResources(ctx, "db_"+safe, "p_"+safe)
}

func (a *Admin) dropResources(ctx context.Context, dbName, roleName string) error {
	_, _ = a.pool.Exec(ctx, fmt.Sprintf(
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = %s AND pid <> pg_backend_pid()",
		quoteLiteral(dbName),
	))
	if _, err := a.pool.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s", quoteIdent(dbName))); err != nil {
		return fmt.Errorf("postgres: drop database: %w", err)
	}
	if _, err := a.pool.Exec(ctx, fmt.Sprintf("DROP ROLE IF EXISTS %s", quoteIdent(roleName))); err != nil {
		return fmt.Errorf("postgres: drop role: %w", err)
	}
	return nil
}

func buildProjectDSN(adminURL, user, password, dbName string) (string, error) {
	u, err := url.Parse(adminURL)
	if err != nil {
		return "", fmt.Errorf("postgres: parse admin url: %w", err)
	}
	u.User = url.UserPassword(user, password)
	u.Path = "/" + dbName
	q := u.Query()
	if q.Get("sslmode") == "" {
		q.Set("sslmode", "disable")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func databaseNameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Path, "/")
}

func userNameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return ""
	}
	return u.User.Username()
}

// hardenAdminDB strips PUBLIC CONNECT on the admin database so project roles
// cannot open it. The admin login role is re-granted CONNECT explicitly.
func (a *Admin) hardenAdminDB(ctx context.Context) {
	adminDB := databaseNameFromURL(a.adminURL)
	adminUser := userNameFromURL(a.adminURL)
	if adminDB == "" {
		return
	}
	_, _ = a.pool.Exec(ctx,
		fmt.Sprintf("REVOKE CONNECT ON DATABASE %s FROM PUBLIC", quoteIdent(adminDB)),
	)
	if adminUser != "" {
		_, _ = a.pool.Exec(ctx,
			fmt.Sprintf("GRANT CONNECT ON DATABASE %s TO %s", quoteIdent(adminDB), quoteIdent(adminUser)),
		)
	}
}

func randomPassword(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("postgres: generate password: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func quoteLiteral(s string) string {
	return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
}

var _ Provisioner = (*Admin)(nil)
