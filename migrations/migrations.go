// Package migrations holds the database's changes, one SQL file each,
// applied in name order when the service starts (see
// internal/store/postgres.Migrate). Add yours as the next number:
// 001_add_something.sql.
package migrations

import "embed"

// Files is every .sql file in this folder, built into the service.
//
//go:embed *.sql
var Files embed.FS
