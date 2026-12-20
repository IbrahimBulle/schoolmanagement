package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/google/uuid"
)

type guardianAccount struct {
	ID          uuid.UUID           `json:"id"`
	Name        string              `json:"name"`
	PhoneNumber string              `json:"phoneNumber"`
	Active      bool                `json:"active"`
	Children    []guardianChildLink `json:"children"`
}

type guardianChildLink struct {
	StudentID       uuid.UUID `json:"studentId"`
	StudentName     string    `json:"studentName"`
	AdmissionNumber string    `json:"admissionNumber"`
	ClassName       string    `json:"className"`
}

// GetGuardians lists guardian portal accounts in the school. Parents and
// students share the student portal role; a guardian is a portal account
// without its own student record, linked to children.
func (h *Apiconfig) GetGuardians(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT u.id, u.name, COALESCE(u.phone_number, ''), u.active
		FROM users u
		WHERE u.school_id = $1 AND u.role = 'student'
		  AND NOT EXISTS (SELECT 1 FROM students own WHERE own.user_id = u.id)
		ORDER BY u.name`, school)
	if err != nil {
		http.Error(w, "could not load guardians", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	accounts := make([]guardianAccount, 0)
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var a guardianAccount
		if err := rows.Scan(&a.ID, &a.Name, &a.PhoneNumber, &a.Active); err != nil {
			http.Error(w, "could not read guardians", http.StatusInternalServerError)
			return
		}
		a.Children = []guardianChildLink{}
		index[a.ID] = len(accounts)
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "could not read guardians", http.StatusInternalServerError)
		return
	}
	linkRows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT g.portal_user_id, s.id, su.name, s.admission_number, COALESCE(c.name, '')
		FROM guardian_links g
		JOIN students s ON s.id = g.student_id
		JOIN users su ON su.id = s.user_id
		LEFT JOIN classes c ON c.id = s.class_id
		WHERE g.school_id = $1
		ORDER BY su.name`, school)
	if err != nil {
		http.Error(w, "could not load guardian links", http.StatusInternalServerError)
		return
	}
	defer linkRows.Close()
	for linkRows.Next() {
		var portalID uuid.UUID
		var child guardianChildLink
		if err := linkRows.Scan(&portalID, &child.StudentID, &child.StudentName, &child.AdmissionNumber, &child.ClassName); err != nil {
			http.Error(w, "could not read guardian links", http.StatusInternalServerError)
			return
		}
		if i, ok := index[portalID]; ok {
			accounts[i].Children = append(accounts[i].Children, child)
		}
	}
	writeJSON(w, accounts)
}

func (h *Apiconfig) verifyStudentsInSchool(r *http.Request, school uuid.UUID, studentIDs []uuid.UUID) error {
	for _, id := range studentIDs {
		var exists bool
		err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM students WHERE id=$1 AND school_id=$2)`, id, school).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("one or more students were not found in your school")
		}
	}
	return nil
}

func (h *Apiconfig) CreateGuardian(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name        string      `json:"name"`
		PhoneNumber string      `json:"phoneNumber"`
		StudentIDs  []uuid.UUID `json:"studentIds"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	if req.Name == "" || req.PhoneNumber == "" {
		http.Error(w, "name and phoneNumber are required", http.StatusBadRequest)
		return
	}
	if len(req.StudentIDs) == 0 || !isValidUUIDList(req.StudentIDs) {
		http.Error(w, "select at least one valid student", http.StatusBadRequest)
		return
	}
	if err := h.verifyStudentsInSchool(r, school, req.StudentIDs); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", http.StatusInternalServerError)
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		http.Error(w, "could not create guardian", http.StatusInternalServerError)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not create guardian", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	var existingID uuid.UUID
	var existingRole string
	err = tx.QueryRowContext(r.Context(), `SELECT id, role FROM users WHERE school_id=$1 AND phone_number=$2`, school, req.PhoneNumber).Scan(&existingID, &existingRole)
	portalUserID := existingID
	created := false
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(r.Context(),
			`INSERT INTO users(name, phone_number, password_hash, role, school_id) VALUES($1,$2,$3,'student',$4) RETURNING id`,
			req.Name, req.PhoneNumber, hash, school).Scan(&portalUserID)
		if err != nil {
			http.Error(w, "could not create guardian account", http.StatusInternalServerError)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password) VALUES($1,TRUE) ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, portalUserID); err != nil {
			http.Error(w, "could not create guardian account", http.StatusInternalServerError)
			return
		}
		created = true
	} else if err != nil {
		http.Error(w, "could not check existing account", http.StatusInternalServerError)
		return
	} else if existingRole != "student" {
		http.Error(w, "this phone number belongs to a staff account; use another number", http.StatusConflict)
		return
	} else {
		var hasOwnStudent bool
		_ = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM students WHERE user_id=$1)`, portalUserID).Scan(&hasOwnStudent)
		if hasOwnStudent {
			http.Error(w, "this phone number belongs to a student account; use another number for a guardian", http.StatusConflict)
			return
		}
	}
	for _, studentID := range req.StudentIDs {
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO guardian_links(school_id, portal_user_id, student_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`,
			school, portalUserID, studentID); err != nil {
			http.Error(w, "could not link students", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not save guardian", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "guardian.create", "user", portalUserID.String(), map[string]any{"name": req.Name, "students": len(req.StudentIDs), "reused": !created})
	response := map[string]any{"id": portalUserID, "name": req.Name, "phoneNumber": req.PhoneNumber, "message": "Guardian account ready"}
	if created {
		response["defaultPassword"] = password
	}
	writeJSONStatus(w, http.StatusCreated, response)
}

func (h *Apiconfig) UpdateGuardianStudents(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	guardianID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid guardian id", http.StatusBadRequest)
		return
	}
	var req struct {
		StudentIDs []uuid.UUID `json:"studentIds"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !isValidUUIDList(req.StudentIDs) {
		http.Error(w, "invalid student ids", http.StatusBadRequest)
		return
	}
	if err := h.verifyStudentsInSchool(r, school, req.StudentIDs); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var valid bool
	if err := h.DBConn.QueryRowContext(r.Context(), `
		SELECT EXISTS(
			SELECT 1 FROM users u WHERE u.id=$1 AND u.school_id=$2 AND u.role='student'
			  AND NOT EXISTS (SELECT 1 FROM students own WHERE own.user_id=u.id)
		)`, guardianID, school).Scan(&valid); err != nil || !valid {
		http.Error(w, "guardian account not found", http.StatusNotFound)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update guardian", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM guardian_links WHERE portal_user_id=$1 AND school_id=$2`, guardianID, school); err != nil {
		http.Error(w, "could not update guardian", http.StatusInternalServerError)
		return
	}
	for _, studentID := range req.StudentIDs {
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO guardian_links(school_id, portal_user_id, student_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`,
			school, guardianID, studentID); err != nil {
			http.Error(w, "could not update guardian links", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not update guardian", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "guardian.update_links", "user", guardianID.String(), map[string]any{"students": len(req.StudentIDs)})
	writeJSON(w, map[string]any{"id": guardianID, "studentIds": req.StudentIDs})
}
