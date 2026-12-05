// Package db holds the SQL assets that ship inside the binary.
package db

import "embed"

// MigrationsFS carries the goose migrations so a built binary can migrate a
// database without the repository being present.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
