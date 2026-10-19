// Package postgres provisions isolated per-project Postgres databases and roles.
//
// The [Provisioner] interface is the dependency surface used by the control plane:
//
//   - Provision creates a project's role and database and returns a connection DSN.
//   - Drop tears down that project's role and database.
//
// # Admin provisioner
//
// [Admin] (constructed via [NewProvisioner]) connects with an admin DSN from
// [AdminURL]: POSTGRES_ADMIN_URL when set, else the local default
// postgres://shipyard:shipyard@127.0.0.1:5432/shipyard?sslmode=disable.
// DATABASE_URL is not used as admin (it is the per-project app inject key).
//
// For each projectID, identifiers are derived from [SafeID] (alphanumeric,
// lowercased): role p_<SafeID> and database db_<SafeID>. The role is LOGIN
// with a random password only (NOSUPERUSER/NOCREATEDB/NOCREATEROLE). The
// database is created from template0 and owned by that role.
//
// Noisy-neighbor guards applied at provision time:
//
//   - [DefaultConnectionLimit] on both ROLE and DATABASE (CONNECTION LIMIT)
//   - [DefaultStatementTimeout] via ALTER DATABASE SET statement_timeout
//
// # Testing
//
// [Memory] is an in-memory Provisioner for unit tests; it returns deterministic
// fake DSNs with the same p_/db_ naming and never talks to Postgres.
// Integration tests against a real server are gated by SHIPYARD_TEST_PG=1.
package postgres

import "context"

// Provisioner creates and tears down per-project Postgres databases.
//
// Implementations sanitize projectID (typically via [SafeID]) before naming
// resources. An empty sanitized ID must be rejected.
type Provisioner interface {
	// Provision creates the project's role and database and returns a DSN.
	Provision(ctx context.Context, projectID string) (dsn string, err error)
	// Drop removes the project's database and role.
	Drop(ctx context.Context, projectID string) error
}
