package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Keep this list in foreign-key order. It contains every application data table.
var backupTables = []string{
	"users", "classes", "units", "terms", "students", "teachers",
	"student_units", "teaching_assignments", "marks", "fee_structures",
	"fee_structure_items", "student_fee_accounts", "payments", "fee_templates",
	"fee_template_items", "student_fee_account_items", "user_password_state",
	"mpesa_payment_attempts", "grading_scales",
}

type schoolBackup struct {
	Format            string                              `json:"format"`
	Version           int                                 `json:"version"`
	CreatedAt         time.Time                           `json:"createdAt"`
	AdmissionSequence int64                               `json:"admissionSequence"`
	Tables            map[string][]map[string]interface{} `json:"tables"`
}

func (api *Apiconfig) DownloadBackup(w http.ResponseWriter, r *http.Request) {
	tx, err := api.DBConn.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		http.Error(w, "Could not read backup data", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	backup := schoolBackup{Format: "northstar-school-backup", Version: 1, CreatedAt: time.Now().UTC(), Tables: make(map[string][]map[string]interface{}, len(backupTables))}
	if err := tx.QueryRowContext(r.Context(), "SELECT last_value FROM admission_number_seq").Scan(&backup.AdmissionSequence); err != nil {
		http.Error(w, "Could not read backup data", http.StatusInternalServerError)
		return
	}
	for _, table := range backupTables {
		rows, err := tx.QueryContext(r.Context(), `SELECT * FROM "`+table+`"`)
		if err != nil {
			http.Error(w, "Could not read backup data", http.StatusInternalServerError)
			return
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			http.Error(w, "Could not read backup data", http.StatusInternalServerError)
			return
		}
		for rows.Next() {
			values := make([]interface{}, len(columns))
			scan := make([]interface{}, len(columns))
			for i := range values {
				scan[i] = &values[i]
			}
			if err := rows.Scan(scan...); err != nil {
				rows.Close()
				http.Error(w, "Could not read backup data", http.StatusInternalServerError)
				return
			}
			item := make(map[string]interface{}, len(columns))
			for i, name := range columns {
				if b, ok := values[i].([]byte); ok {
					item[name] = string(b)
				} else {
					item[name] = values[i]
				}
			}
			backup.Tables[table] = append(backup.Tables[table], item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			http.Error(w, "Could not read backup data", http.StatusInternalServerError)
			return
		}
		rows.Close()
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "Could not finish backup", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="school-backup-`+time.Now().Format("2006-01-02")+`.json"`)
	if err := json.NewEncoder(w).Encode(backup); err != nil {
		return
	}
}

func (api *Apiconfig) RestoreBackup(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	var backup schoolBackup
	if err := decoder.Decode(&backup); err != nil {
		http.Error(w, "Invalid backup JSON", http.StatusBadRequest)
		return
	}
	if backup.Format != "northstar-school-backup" || backup.Version != 1 || backup.Tables == nil {
		http.Error(w, "Unsupported backup format or version", http.StatusBadRequest)
		return
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		http.Error(w, "Backup must contain one JSON document", http.StatusBadRequest)
		return
	}
	allowed := make(map[string]bool, len(backupTables))
	for _, table := range backupTables {
		allowed[table] = true
	}
	for table := range backup.Tables {
		if !allowed[table] {
			http.Error(w, "Backup contains an unknown table", http.StatusBadRequest)
			return
		}
	}
	for _, table := range backupTables {
		if _, ok := backup.Tables[table]; !ok {
			// Older version-1 backups predate the CBC grading scale table.
			if table == "grading_scales" {
				continue
			}
			http.Error(w, "Backup is missing table: "+table, http.StatusBadRequest)
			return
		}
	}

	tx, err := api.DBConn.BeginTx(r.Context(), &sql.TxOptions{})
	if err != nil {
		http.Error(w, "Could not start restore", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	restoreTables := make([]string, 0, len(backupTables))
	for _, table := range backupTables {
		if table == "grading_scales" {
			if _, included := backup.Tables[table]; !included {
				continue
			}
		}
		restoreTables = append(restoreTables, table)
	}
	quoted := make([]string, len(restoreTables))
	for i, table := range restoreTables {
		quoted[i] = `"` + table + `"`
	}
	if _, err = tx.ExecContext(r.Context(), "TRUNCATE "+strings.Join(quoted, ",")+" RESTART IDENTITY CASCADE"); err != nil {
		http.Error(w, "Could not clear existing data", http.StatusInternalServerError)
		return
	}
	for _, table := range restoreTables {
		for _, record := range backup.Tables[table] {
			columns := make([]string, 0, len(record))
			args := make([]interface{}, 0, len(record))
			marks := make([]string, 0, len(record))
			for column, value := range record {
				if strings.ContainsAny(column, `";`) {
					http.Error(w, "Invalid column in backup", http.StatusBadRequest)
					return
				}
				if number, ok := value.(json.Number); ok {
					value = number.String()
				}
				columns = append(columns, `"`+column+`"`)
				args = append(args, value)
				marks = append(marks, fmt.Sprintf("$%d", len(args)))
			}
			if len(columns) == 0 {
				http.Error(w, "Backup contains an empty record", http.StatusBadRequest)
				return
			}
			query := `INSERT INTO "` + table + `" (` + strings.Join(columns, ",") + ") VALUES (" + strings.Join(marks, ",") + ")"
			if _, err = tx.ExecContext(r.Context(), query, args...); err != nil {
				http.Error(w, "Backup data does not match this database", http.StatusBadRequest)
				return
			}
		}
	}
	sequence := backup.AdmissionSequence
	if sequence < 1 {
		sequence = 1
	}
	if _, err = tx.ExecContext(r.Context(), "SELECT setval('admission_number_seq', $1, true)", sequence); err != nil {
		http.Error(w, "Could not restore ID sequence", http.StatusInternalServerError)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "Could not finish restore", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"message":"Backup restored successfully"}`))
}
