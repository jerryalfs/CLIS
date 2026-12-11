//go:build postgres

package syncstore

// Registers the "pgx" driver with database/sql. Kept behind the "postgres" build tag so the
// project builds where the module proxy is unreachable; run `go get github.com/jackc/pgx/v5`
// once, then build and test with -tags postgres.
import _ "github.com/jackc/pgx/v5/stdlib"
