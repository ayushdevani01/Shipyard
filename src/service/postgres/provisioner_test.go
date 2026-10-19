package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/ayushdevani01/shipyard/src/service/postgres"
)

// Expected resource-guard values — prefer exported provisioner constants.
var (
	wantStatementTimeoutMS = mustTimeoutMS(postgres.DefaultStatementTimeout)
	wantConnectionLimit    = postgres.DefaultConnectionLimit
)

func mustTimeoutMS(s string) int {
	var ms int
	if _, err := fmt.Sscanf(s, "%d", &ms); err != nil {
		return 5000
	}
	return ms
}

func testRealProvisioner(t *testing.T) *postgres.Admin {
	t.Helper()
	if os.Getenv("SHIPYARD_TEST_PG") != "1" {
		t.Skip("SHIPYARD_TEST_PG not set")
	}
	// 15s so docker compose cold starts are less flaky.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, err := postgres.NewProvisioner(postgres.AdminURL())
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := p.Ping(ctx); err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() {
		p.Close()
	})
	return p
}

func uniqueProjectID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s%s%s", prefix, time.Now().Format("150405"), hex.EncodeToString(b[:]))
}

func provisionProject(t *testing.T, p *postgres.Admin, prefix string) (projectID, dsn string) {
	t.Helper()
	projectID = uniqueProjectID(prefix)
	t.Cleanup(func() {
		if err := p.Drop(context.Background(), projectID); err != nil {
			t.Logf("cleanup Drop(%s): %v", projectID, err)
		}
	})
	dsn, err := p.Provision(context.Background(), projectID)
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if dsn == "" {
		t.Fatal("expected non-empty DSN")
	}
	return projectID, dsn
}

func openProjectDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestProvisioner_provisionAndConnect(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	_, dsn := provisionProject(t, p, "testproj")

	db := openProjectDB(t, dsn)
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("PingContext: %v", err)
	}
}

func TestProvisioner_selectOne(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	_, dsn := provisionProject(t, p, "sel1")

	db := openProjectDB(t, dsn)
	var one int
	if err := db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		t.Fatalf("SELECT 1: %v", err)
	}
	if one != 1 {
		t.Fatalf("SELECT 1 = %d, want 1", one)
	}
}

func TestProvisioner_createTableAsOwner(t *testing.T) {
	// Usable DSN means the project role can DDL in public (Drizzle migrations).
	ctx := context.Background()
	p := testRealProvisioner(t)
	_, dsn := provisionProject(t, p, "ddl1")

	db := openProjectDB(t, dsn)
	if _, err := db.ExecContext(ctx, `CREATE TABLE shipyard_probe (id int PRIMARY KEY)`); err != nil {
		t.Fatalf("CREATE TABLE as project role: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO shipyard_probe (id) VALUES (1)`); err != nil {
		t.Fatalf("INSERT: %v", err)
	}
	var id int
	if err := db.QueryRowContext(ctx, `SELECT id FROM shipyard_probe`).Scan(&id); err != nil {
		t.Fatalf("SELECT: %v", err)
	}
	if id != 1 {
		t.Fatalf("id = %d, want 1", id)
	}
}

func TestProvisioner_mixedCaseProjectIDConnects(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	projectID := "MixedCase-" + time.Now().Format("150405") + hex.EncodeToString([]byte{9, 8})
	t.Cleanup(func() {
		_ = p.Drop(context.Background(), projectID)
	})

	dsn, err := p.Provision(ctx, projectID)
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	safe := postgres.SafeID(projectID)
	if safe != strings.ToLower(safe) {
		t.Fatalf("SafeID not lowercased: %q", safe)
	}
	if !strings.Contains(dsn, "p_"+safe) || !strings.Contains(dsn, "db_"+safe) {
		t.Fatalf("DSN %q missing lowercased p_/db_ names for %q", dsn, safe)
	}

	db := openProjectDB(t, dsn)
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("PingContext with mixed-case project id: %v", err)
	}
}

func TestProvisioner_dropRemovesDatabase(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	projectID := uniqueProjectID("dropproj")

	dsn, err := p.Provision(ctx, projectID)
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if err := p.Drop(ctx, projectID); err != nil {
		t.Fatalf("Drop: %v", err)
	}

	db := openProjectDB(t, dsn)
	if err := db.PingContext(ctx); err == nil {
		t.Fatal("expected ping to fail after Drop")
	}
}

func TestProvisioner_sanitizesProjectID(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	projectID := "safe-id_@" + time.Now().Format("150405") + hex.EncodeToString([]byte{1, 2})

	t.Cleanup(func() {
		_ = p.Drop(context.Background(), projectID)
	})

	dsn, err := p.Provision(ctx, projectID)
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	wantSubstr := "db_safeid"
	if !strings.Contains(dsn, wantSubstr) {
		t.Fatalf("DSN %q should contain %q", dsn, wantSubstr)
	}
}

func TestProvisioner_statementTimeoutApplied(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	_, dsn := provisionProject(t, p, "stmto")

	db := openProjectDB(t, dsn)
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("PingContext: %v", err)
	}

	var shown string
	if err := db.QueryRowContext(ctx, "SHOW statement_timeout").Scan(&shown); err != nil {
		t.Fatalf("SHOW statement_timeout: %v", err)
	}
	gotMS, err := parsePostgresTimeoutMS(shown)
	if err != nil {
		t.Fatalf("parse statement_timeout %q: %v", shown, err)
	}
	if gotMS != wantStatementTimeoutMS {
		t.Fatalf("statement_timeout = %dms (%q), want %dms", gotMS, shown, wantStatementTimeoutMS)
	}

	// Cross-check database-level GUC via pg_db_role_setting (setrole 0 = DB default).
	admin, err := sql.Open("pgx", postgres.AdminURL())
	if err != nil {
		t.Fatalf("admin sql.Open: %v", err)
	}
	defer admin.Close()

	dbName := dsnDBName(t, dsn)
	var setting string
	err = admin.QueryRowContext(ctx, `
		SELECT s.setconfig[1]
		FROM pg_db_role_setting s
		JOIN pg_database d ON d.oid = s.setdatabase
		WHERE d.datname = $1 AND s.setrole = 0
	`, dbName).Scan(&setting)
	if err == sql.ErrNoRows {
		t.Fatal("expected pg_db_role_setting row for statement_timeout")
	}
	if err != nil {
		t.Fatalf("pg_db_role_setting: %v", err)
	}
	if !strings.Contains(setting, "statement_timeout") {
		t.Fatalf("pg_db_role_setting setconfig = %q, want statement_timeout", setting)
	}
}

func TestProvisioner_connectionLimits(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	projectID, dsn := provisionProject(t, p, "connlim")

	safe := postgres.SafeID(projectID)
	roleName := "p_" + safe
	dbName := "db_" + safe
	if !strings.Contains(dsn, roleName) || !strings.Contains(dsn, dbName) {
		t.Fatalf("DSN %q should mention role %q and db %q", dsn, roleName, dbName)
	}

	admin, err := sql.Open("pgx", postgres.AdminURL())
	if err != nil {
		t.Fatalf("admin sql.Open: %v", err)
	}
	defer admin.Close()

	var roleLimit int
	if err := admin.QueryRowContext(ctx,
		`SELECT rolconnlimit FROM pg_roles WHERE rolname = $1`, roleName,
	).Scan(&roleLimit); err != nil {
		t.Fatalf("rolconnlimit: %v", err)
	}
	if roleLimit != wantConnectionLimit {
		t.Fatalf("rolconnlimit = %d, want %d (provisioner DefaultConnectionLimit)", roleLimit, wantConnectionLimit)
	}

	var dbLimit int
	if err := admin.QueryRowContext(ctx,
		`SELECT datconnlimit FROM pg_database WHERE datname = $1`, dbName,
	).Scan(&dbLimit); err != nil {
		t.Fatalf("datconnlimit: %v", err)
	}
	if dbLimit != wantConnectionLimit {
		t.Fatalf("datconnlimit = %d, want %d (provisioner DefaultConnectionLimit)", dbLimit, wantConnectionLimit)
	}
}

func TestProvisioner_cannotConnectOtherProjectDB(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	_, dsnA := provisionProject(t, p, "isola")
	_, dsnB := provisionProject(t, p, "isolb")

	dbNameA := dsnDBName(t, dsnA)
	crossDSN, err := rewriteDSNDatabase(dsnB, dbNameA)
	if err != nil {
		t.Fatalf("rewrite DSN: %v", err)
	}

	db, err := sql.Open("pgx", crossDSN)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()

	// PUBLIC CONNECT is revoked on each provisioned DB.
	if err := db.PingContext(ctx); err == nil {
		t.Fatal("expected project B role ping to project A database to fail")
	}
}

func TestProvisioner_cannotConnectAdminDB(t *testing.T) {
	ctx := context.Background()
	p := testRealProvisioner(t)
	_, dsn := provisionProject(t, p, "isoladm")

	adminDB := dsnDBName(t, postgres.AdminURL())
	if adminDB == "" {
		adminDB = "shipyard"
	}
	adminDSN, err := rewriteDSNDatabase(dsn, adminDB)
	if err != nil {
		t.Fatalf("rewrite DSN: %v", err)
	}

	db, err := sql.Open("pgx", adminDSN)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()

	// hardenAdminDB revokes PUBLIC CONNECT on the admin DB; project roles must fail.
	if err := db.PingContext(ctx); err == nil {
		t.Fatal("expected project role ping to admin database to fail")
	}
}

func dsnDBName(t *testing.T, dsn string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	return strings.TrimPrefix(u.Path, "/")
}

func rewriteDSNDatabase(dsn, dbName string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	u.Path = "/" + dbName
	return u.String(), nil
}

// parsePostgresTimeoutMS converts SHOW statement_timeout output to milliseconds.
// Accepts forms like "5s", "5000ms", "00:00:05".
func parsePostgresTimeoutMS(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" {
		return 0, nil
	}
	if strings.HasSuffix(s, "ms") {
		var ms int
		_, err := fmt.Sscanf(s, "%dms", &ms)
		return ms, err
	}
	if strings.HasSuffix(s, "s") && !strings.Contains(s, ":") {
		var sec float64
		_, err := fmt.Sscanf(s, "%fs", &sec)
		if err != nil {
			return 0, err
		}
		return int(sec * 1000), nil
	}
	if strings.Contains(s, ":") {
		var h, m, sec int
		n, err := fmt.Sscanf(s, "%d:%d:%d", &h, &m, &sec)
		if err != nil || n != 3 {
			return 0, fmt.Errorf("unrecognized interval %q", s)
		}
		return ((h*60+m)*60 + sec) * 1000, nil
	}
	var ms int
	if _, err := fmt.Sscanf(s, "%d", &ms); err == nil {
		return ms, nil
	}
	return 0, fmt.Errorf("unrecognized timeout %q", s)
}
