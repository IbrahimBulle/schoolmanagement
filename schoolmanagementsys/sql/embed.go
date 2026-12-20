package sqlmigrations

import "embed"

// Files embeds every schema migration. The migrate package applies them in
// filename order and records applied versions in schema_migrations.
//
//go:embed schema/*.sql
var Files embed.FS
