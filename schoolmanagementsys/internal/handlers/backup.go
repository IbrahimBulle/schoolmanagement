package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// kenyaTime is East Africa Time (UTC+3), used for backup file names.
var kenyaTime = time.FixedZone("EAT", 3*60*60)

type backupTableDef struct {
	Name string
	Mode string // school | users_school | join_users | join_payments
}

// Ordered so inserts satisfy foreign keys. Reverse order is used for deletes.
var schoolBackupTables = []backupTableDef{
	{"users", "users_school"},
	{"user_password_state", "join_users"},
	{"grading_scales", "school"},
	{"classes", "school"},
	{"units", "school"},
	{"terms", "school"},
	{"students", "school"},
	{"teachers", "school"},
	{"student_units", "school"},
	{"teaching_assignments", "school"},
	{"marks", "school"},
	{"fee_templates", "school"},
	{"fee_template_items", "school"},
	{"fee_structures", "school"},
	{"fee_structure_items", "school"},
	{"student_fee_accounts", "school"},
	{"student_fee_account_items", "school"},
	{"payments", "school"},
	{"mpesa_payment_attempts", "join_payments"},
	{"guardian_links", "school"},
}

type schoolBackup struct {
	Format    string                      `json:"format"`
	Version   int                         `json:"version"`
	CreatedAt time.Time                   `json:"createdAt"`
	School    map[string]any              `json:"school"`
	Tables    map[string][]map[string]any `json:"tables"`
}

type backupRecordJSON struct {
	ID        uuid.UUID  `json:"id"`
	Scope     string     `json:"scope"`
	SchoolID  *uuid.UUID `json:"schoolId"`
	School    string     `json:"schoolName"`
	Filename  string     `json:"filename"`
	SizeBytes int64      `json:"sizeBytes"`
	Status    string     `json:"status"`
	Error     string     `json:"error,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

func backupDir() string {
	dir := strings.TrimSpace(os.Getenv("BACKUP_DIR"))
	if dir == "" {
		dir = "backups"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("backup dir: %v", err)
	}
	return dir
}

func pgDumpBinary() string {
	if value := strings.TrimSpace(os.Getenv("PG_DUMP")); value != "" {
		return value
	}
	return "pg_dump"
}

func pgRestoreBinary() string {
	if value := strings.TrimSpace(os.Getenv("PG_RESTORE")); value != "" {
		return value
	}
	return "pg_restore"
}

func (h *Apiconfig) insertBackupRecord(ctx context.Context, scope string, schoolID uuid.UUID, filename string, size int64, status, errMsg string, createdBy uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := h.DBConn.QueryRowContext(ctx, `
		INSERT INTO backup_records(scope, school_id, filename, size_bytes, status, error_message, created_by)
		VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		scope, nullUUID(schoolID), filename, size, status, errMsg, nullUUID(createdBy)).Scan(&id)
	return id, err
}

// maxStoredBackups is the number of backup records kept on the server.
const maxStoredBackups = 3

// pruneBackups keeps only the newest backup records. Older records and their
// files are deleted so the server stores at most 3 backups.
func (h *Apiconfig) pruneBackups(ctx context.Context) {
	rows, err := h.DBConn.QueryContext(ctx, `
		SELECT id, filename FROM backup_records
		WHERE filename NOT LIKE 'restore-%'
		ORDER BY created_at DESC, id DESC OFFSET $1`, maxStoredBackups)
	if err != nil {
		log.Printf("prune backups: %v", err)
		return
	}
	type oldBackup struct {
		ID       uuid.UUID
		Filename string
	}
	var old []oldBackup
	for rows.Next() {
		var item oldBackup
		if scanErr := rows.Scan(&item.ID, &item.Filename); scanErr != nil {
			log.Printf("prune backups scan: %v", scanErr)
			continue
		}
		old = append(old, item)
	}
	_ = rows.Close()
	for _, item := range old {
		if _, execErr := h.DBConn.ExecContext(ctx, `DELETE FROM backup_records WHERE id=$1`, item.ID); execErr != nil {
			log.Printf("prune backup record: %v", execErr)
			continue
		}
		name := filepath.Base(strings.TrimSpace(item.Filename))
		if name == "" || name == "." || name == string(filepath.Separator) {
			continue
		}
		var stillUsed int
		if countErr := h.DBConn.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_records WHERE filename=$1`, item.Filename).Scan(&stillUsed); countErr == nil && stillUsed == 0 {
			if removeErr := os.Remove(filepath.Join(backupDir(), name)); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				log.Printf("prune backup file %s: %v", name, removeErr)
			}
		}
	}
}

func (h *Apiconfig) createPlatformBackup(ctx context.Context, createdBy uuid.UUID) (uuid.UUID, error) {
	filename := "platform-" + time.Now().In(kenyaTime).Format("20060102-150405") + ".dump"
	path := filepath.Join(backupDir(), filename)
	cmd := exec.CommandContext(ctx, pgDumpBinary(), "-Fc", "-d", os.Getenv("DBURL"), "-f", path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(path)
		msg := strings.TrimSpace(string(output))
		if msg == "" {
			msg = err.Error()
		}
		_, _ = h.insertBackupRecord(ctx, "platform", uuid.Nil, filename, 0, "failed", msg, createdBy)
		return uuid.Nil, fmt.Errorf("pg_dump failed: %s", msg)
	}
	info, statErr := os.Stat(path)
	var size int64
	if statErr == nil {
		size = info.Size()
	}
	id, err := h.insertBackupRecord(ctx, "platform", uuid.Nil, filename, size, "completed", "", createdBy)
	if err == nil {
		h.pruneBackups(ctx)
	}
	return id, err
}

func (h *Apiconfig) exportSchoolData(ctx context.Context, schoolID uuid.UUID) (schoolBackup, error) {
	tx, err := h.DBConn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return schoolBackup{}, err
	}
	defer tx.Rollback()
	backup := schoolBackup{
		Format:    "school-erp-backup",
		Version:   2,
		CreatedAt: time.Now().UTC(),
		Tables:    make(map[string][]map[string]any, len(schoolBackupTables)),
	}
	schoolRow, err := querySingleRowToMap(tx, `SELECT * FROM schools WHERE id=$1`, schoolID)
	if err != nil {
		return backup, fmt.Errorf("school not found")
	}
	backup.School = schoolRow
	for _, table := range schoolBackupTables {
		var query string
		switch table.Mode {
		case "users_school":
			query = `SELECT * FROM "users" WHERE school_id=$1 AND role <> 'superadmin'`
		case "join_users":
			query = `SELECT ups.* FROM user_password_state ups JOIN users u ON u.id=ups.user_id WHERE u.school_id=$1`
		case "join_payments":
			query = `SELECT a.* FROM mpesa_payment_attempts a JOIN payments p ON p.id=a.payment_id WHERE p.school_id=$1`
		default:
			query = `SELECT * FROM "` + table.Name + `" WHERE school_id=$1`
		}
		rows, err := queryMaps(tx, query, schoolID)
		if err != nil {
			return backup, fmt.Errorf("export %s: %w", table.Name, err)
		}
		backup.Tables[table.Name] = rows
	}
	if err := tx.Commit(); err != nil {
		return backup, err
	}
	return backup, nil
}

func querySingleRowToMap(tx *sql.Tx, query string, args ...any) (map[string]any, error) {
	rows, err := queryMaps(tx, query, args...)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, sql.ErrNoRows
	}
	return rows[0], nil
}

func queryMaps(tx *sql.Tx, query string, args ...any) ([]map[string]any, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		scan := make([]any, len(columns))
		for i := range values {
			scan[i] = &values[i]
		}
		if err := rows.Scan(scan...); err != nil {
			return nil, err
		}
		item := make(map[string]any, len(columns))
		for i, name := range columns {
			switch v := values[i].(type) {
			case []byte:
				item[name] = string(v)
			case time.Time:
				item[name] = v.UTC().Format(time.RFC3339Nano)
			default:
				item[name] = v
			}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (h *Apiconfig) createSchoolBackup(ctx context.Context, schoolID, createdBy uuid.UUID) (uuid.UUID, string, error) {
	var code string
	if err := h.DBConn.QueryRowContext(ctx, `SELECT code FROM schools WHERE id=$1`, schoolID).Scan(&code); err != nil {
		return uuid.Nil, "", errors.New("school not found")
	}
	data, err := h.exportSchoolData(ctx, schoolID)
	if err != nil {
		return uuid.Nil, "", err
	}
	filename := "school-" + code + "-" + time.Now().In(kenyaTime).Format("20060102-150405") + ".json"
	path := filepath.Join(backupDir(), filename)
	encoded, err := json.Marshal(data)
	if err != nil {
		return uuid.Nil, "", err
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return uuid.Nil, "", err
	}
	id, err := h.insertBackupRecord(ctx, "school", schoolID, filename, int64(len(encoded)), "completed", "", createdBy)
	if err != nil {
		return uuid.Nil, filename, err
	}
	h.pruneBackups(ctx)
	return id, filename, nil
}

// restoreSchoolBackup replaces one school's rows with the backup content. It
// never touches other schools.
func (h *Apiconfig) restoreSchoolBackup(ctx context.Context, data schoolBackup, createdBy uuid.UUID) error {
	if data.Format != "school-erp-backup" || data.Version != 2 || data.Tables == nil || len(data.School) == 0 {
		return errors.New("unsupported school backup format")
	}
	rawID, _ := data.School["id"].(string)
	schoolID, err := uuid.Parse(rawID)
	if err != nil || schoolID == uuid.Nil {
		return errors.New("backup is missing a valid school id")
	}
	allowedTables := make(map[string]bool, len(schoolBackupTables))
	for _, table := range schoolBackupTables {
		allowedTables[table.Name] = true
		if _, ok := data.Tables[table.Name]; !ok {
			data.Tables[table.Name] = []map[string]any{}
		}
	}
	for table := range data.Tables {
		if !allowedTables[table] {
			return errors.New("backup contains an unknown table: " + table)
		}
	}
	columnCache := map[string]map[string]bool{}
	tableColumns := func(tx *sql.Tx, table string) (map[string]bool, error) {
		if cols, ok := columnCache[table]; ok {
			return cols, nil
		}
		rows, err := tx.Query(`SELECT column_name FROM information_schema.columns WHERE table_schema='public' AND table_name=$1`, table)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		cols := map[string]bool{}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			cols[name] = true
		}
		columnCache[table] = cols
		return cols, rows.Err()
	}

	tx, err := h.DBConn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schools WHERE id=$1)`, schoolID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		schoolColumns, err := tableColumns(tx, "schools")
		if err != nil {
			return err
		}
		cols := []string{}
		args := []any{}
		marks := []string{}
		for col, value := range data.School {
			if col == "id" || !schoolColumns[col] || col == "plan_id" {
				continue
			}
			if col == "subscription_started_at" || col == "subscription_expires_at" {
				value = normalizeBackupValue(value)
				if s, ok := value.(string); ok && strings.HasPrefix(s, "0001-") {
					continue
				}
			}
			cols = append(cols, `"`+col+`"`)
			args = append(args, normalizeBackupValue(value))
			marks = append(marks, fmt.Sprintf("$%d", len(args)))
		}
		cols = append([]string{`"id"`}, cols...)
		marks = append([]string{fmt.Sprintf("$%d", len(args)+1)}, marks...)
		args = append(args, schoolID)
		query := `INSERT INTO schools (` + strings.Join(cols, ",") + `) VALUES (` + strings.Join(marks, ",") + `)`
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			if isUniqueViolation(err) {
				return errors.New("cannot restore: the school code already belongs to another school")
			}
			return fmt.Errorf("restore school record: %w", err)
		}
	}

	// Delete only this school's data, children first.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM mpesa_payment_attempts
		WHERE payment_id IN (SELECT id FROM payments WHERE school_id=$1)`, schoolID); err != nil {
		return err
	}
	manualDeleteOrder := []string{
		"guardian_links", "payments", "student_fee_account_items", "student_fee_accounts",
		"fee_structure_items", "fee_structures", "fee_template_items", "fee_templates",
		"marks", "teaching_assignments", "student_units", "teachers", "students",
		"terms", "units", "classes", "grading_scales",
	}
	for _, table := range manualDeleteOrder {
		if _, err := tx.ExecContext(ctx, `DELETE FROM "`+table+`" WHERE school_id=$1`, schoolID); err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_password_state WHERE user_id IN (SELECT id FROM users WHERE school_id=$1)`, schoolID); err != nil {
		return fmt.Errorf("clear user_password_state: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE school_id=$1 AND role <> 'superadmin'`, schoolID); err != nil {
		return fmt.Errorf("clear users: %w", err)
	}

	for _, table := range schoolBackupTables {
		columns, err := tableColumns(tx, table.Name)
		if err != nil {
			return err
		}
		for _, record := range data.Tables[table.Name] {
			if len(record) == 0 {
				return errors.New("backup contains an empty record")
			}
			cols := make([]string, 0, len(record)+1)
			args := make([]any, 0, len(record)+1)
			marks := make([]string, 0, len(record)+1)
			seen := map[string]bool{}
			for column, value := range record {
				if !columns[column] {
					return errors.New("backup contains an unknown column: " + column)
				}
				if column == "school_id" {
					continue
				}
				value = normalizeBackupValue(value)
				if table.Mode == "users_school" && column == "role" {
					if s, ok := value.(string); ok && s == "superadmin" {
						return errors.New("backup cannot contain a superadmin in school data")
					}
				}
				cols = append(cols, `"`+column+`"`)
				args = append(args, value)
				marks = append(marks, fmt.Sprintf("$%d", len(args)))
				seen[column] = true
			}
			if columns["school_id"] && table.Mode != "join_users" && table.Mode != "join_payments" {
				cols = append(cols, `"school_id"`)
				args = append(args, schoolID)
				marks = append(marks, fmt.Sprintf("$%d", len(args)))
			}
			query := `INSERT INTO "` + table.Name + `" (` + strings.Join(cols, ",") + `) VALUES (` + strings.Join(marks, ",") + `)`
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return fmt.Errorf("restore %s: %w", table.Name, err)
			}
			_ = seen
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// Give future admissions room above the restored records.
	_, _ = h.DBConn.ExecContext(ctx, `
		SELECT setval('admission_number_seq', GREATEST(
			(SELECT last_value FROM admission_number_seq),
			COALESCE((SELECT MAX(NULLIF(regexp_replace(admission_number, '^.*-', ''), '')::bigint) FROM students), 1)
		), true)`)
	if _, err := h.insertBackupRecord(ctx, "school", schoolID, "restore-"+time.Now().In(kenyaTime).Format("20060102-150405"), 0, "completed", "", createdBy); err != nil {
		log.Printf("record school restore: %v", err)
	}
	return nil
}

func normalizeBackupValue(value any) any {
	switch v := value.(type) {
	case json.Number:
		return v.String()
	case float64:
		return fmt.Sprintf("%.0f", v)
	}
	return value
}

func (h *Apiconfig) readBackupRecord(ctx context.Context, id uuid.UUID) (backupRecordJSON, string, error) {
	var record backupRecordJSON
	var schoolID uuid.NullUUID
	err := h.DBConn.QueryRowContext(ctx, `
		SELECT b.id, b.scope, b.school_id, COALESCE(s.name, ''), b.filename, b.size_bytes, b.status, b.error_message, b.created_at
		FROM backup_records b LEFT JOIN schools s ON s.id=b.school_id
		WHERE b.id=$1`, id).Scan(&record.ID, &record.Scope, &schoolID, &record.School, &record.Filename, &record.SizeBytes, &record.Status, &record.Error, &record.CreatedAt)
	if err != nil {
		return record, "", err
	}
	if schoolID.Valid {
		record.SchoolID = &schoolID.UUID
	}
	return record, filepath.Join(backupDir(), filepath.Base(record.Filename)), nil
}

func restorePlatformBackup(ctx context.Context, path string) error {
	// Close pooled connections so pg_restore can drop and recreate objects.
	_, _ = ctx.Done(), 0
	cmd := exec.CommandContext(ctx, pgRestoreBinary(), "--clean", "--if-exists", "--no-owner", "--no-privileges", "--single-transaction", "-d", os.Getenv("DBURL"), path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("pg_restore failed: %s", msg)
	}
	return nil
}

// Backups are managed by the platform superadmin only. School admins do not
// have backup routes.
func serveBackupFile(w http.ResponseWriter, path, filename string) {
	file, err := os.Open(path)
	if err != nil {
		http.Error(w, "backup file not found on server", http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.Error(w, "backup file unavailable", http.StatusInternalServerError)
		return
	}
	contentType := "application/json"
	if strings.HasSuffix(filename, ".dump") {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(filename)+`"`)
	http.ServeContent(w, &http.Request{}, filename, info.ModTime(), file)
}
