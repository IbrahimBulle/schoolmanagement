package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	sqlmigrations "github.com/IbrahimBulle/schoolmanagement/sql"
)

// probe queries detect databases created before migration tracking existed.
// If the probe returns true the migration is recorded as already applied.
var legacyProbes = map[string]string{
	"0001_users.sql": `SELECT to_regclass('public.users') IS NOT NULL`,
	"20261009192832_add_class_id_to_units.sql": `SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_schema='public' AND table_name='units' AND column_name='class_id')`,
	"20261021120000_fee_templates_snapshots_password_state.sql": `SELECT to_regclass('public.fee_templates') IS NOT NULL`,
	"20261021130000_mpesa_stk_attempts.sql":                     `SELECT to_regclass('public.mpesa_payment_attempts') IS NOT NULL`,
	"20261023120000_one_teacher_per_class_unit.sql": `SELECT EXISTS (
		SELECT 1 FROM pg_constraint
		WHERE conrelid = 'teaching_assignments'::regclass
		  AND conname = 'teaching_assignments_class_id_unit_id_key')`,
	"20261026120000_query_performance_indexes.sql": `SELECT to_regclass('public.students_class_status_idx') IS NOT NULL`,
	"20261026130000_cbc_grading_scale.sql":         `SELECT to_regclass('public.grading_scales') IS NOT NULL`,
}

// Run applies all pending migrations safely inside transactions.
func Run(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := sqlmigrations.Files.ReadDir("schema")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var applied bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, name).Scan(&applied); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if applied {
			continue
		}
		if probe, ok := legacyProbes[name]; ok {
			var exists bool
			if err := db.QueryRowContext(ctx, probe).Scan(&exists); err == nil && exists {
				if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES($1) ON CONFLICT DO NOTHING`, name); err != nil {
					return fmt.Errorf("record legacy migration %s: %w", name, err)
				}
				continue
			}
		}
		raw, err := sqlmigrations.Files.ReadFile("schema/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		up := extractUp(string(raw))
		if strings.TrimSpace(up) == "" {
			continue
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, up); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s failed: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
		log.Printf("applied database migration %s", name)
	}
	return nil
}

func extractUp(content string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lower := content
	start := 0
	if idx := strings.Index(lower, "-- +goose Up"); idx >= 0 {
		start = idx + len("-- +goose Up")
	}
	end := len(content)
	if idx := strings.Index(lower[start:], "-- +goose Down"); idx >= 0 {
		end = start + idx
	}
	up := content[start:end]
	lines := strings.Split(up, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "-- +goose") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// WaitForDatabase retries the connection until the database is reachable.
func WaitForDatabase(ctx context.Context, db *sql.DB) error {
	deadline := time.Now().Add(60 * time.Second)
	for {
		err := db.PingContext(ctx)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
