// Package testdb provides helpers shared by integration test packages.
package testdb

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

// sharedTestLockKey serialises integration test packages that share the same
// PostgreSQL database so business queries (for example FIFO auto-draft
// distribution scanning all approved item requests) never pick up fixtures
// from a concurrently running package.
const sharedTestLockKey int64 = 0x45525054455354 // "ERPTEST"

// LockIfConfigured acquires the shared database advisory lock when a test
// database URL is configured. Call the returned function after m.Run().
func LockIfConfigured() func() {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		return func() {}
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "testdb: gagal konek database untuk kunci uji: %v\n", err)
		return func() {}
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, sharedTestLockKey); err != nil {
		fmt.Fprintf(os.Stderr, "testdb: gagal mengambil kunci uji: %v\n", err)
		_ = conn.Close(ctx)
		return func() {}
	}
	return func() {
		_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, sharedTestLockKey)
		_ = conn.Close(ctx)
	}
}
