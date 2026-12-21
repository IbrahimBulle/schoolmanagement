package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateStudent(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name         string `json:"name"`
		PhoneNumber  string `json:"phoneNumber"`
		Password     string `json:"password"`
		ClassID      string `json:"classId"`
		ParentNumber string `json:"parentNumber"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	req.ParentNumber = strings.TrimSpace(req.ParentNumber)
	if req.Name == "" || req.ClassID == "" || req.ParentNumber == "" {
		http.Error(w, "name, classId and parentNumber are required", http.StatusBadRequest)
		return
	}
	classID, err := uuid.Parse(req.ClassID)
	if err != nil {
		http.Error(w, "invalid class ID", http.StatusBadRequest)
		return
	}
	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", http.StatusInternalServerError)
		return
	}
	passwordHash, err := hashPassword(password)
	if err != nil {
		http.Error(w, "failed to prepare student account", http.StatusInternalServerError)
		return
	}
	phoneNumber := sql.NullString{}
	if req.PhoneNumber != "" {
		phoneNumber = sql.NullString{String: req.PhoneNumber, Valid: true}
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "failed to start registration", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var classExists bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM classes WHERE id=$1 AND school_id=$2)`, classID, school).Scan(&classExists); err != nil || !classExists {
		http.Error(w, "class not found in your school", http.StatusBadRequest)
		return
	}
	hasFees, err := classHasFeeTemplate(r.Context(), tx, classID, school)
	if err != nil {
		http.Error(w, "could not verify the class fee template", http.StatusInternalServerError)
		return
	}
	if !hasFees {
		http.Error(w, "cannot enroll a student: this class needs an active fee template with at least one fee item", http.StatusConflict)
		return
	}
	qtx := h.DB.WithTx(tx)
	user, err := qtx.CreateUser(r.Context(), database.CreateUserParams{
		Name:         req.Name,
		PhoneNumber:  phoneNumber,
		PasswordHash: passwordHash,
		Role:         "student",
		SchoolID:     uuid.NullUUID{UUID: school, Valid: true},
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "this phone number is already registered in this school", http.StatusConflict)
			return
		}
		log.Printf("create student user: %v", err)
		http.Error(w, "failed to create student account", http.StatusInternalServerError)
		return
	}
	student, err := qtx.CreateStudent(r.Context(), database.CreateStudentParams{
		UserID:            user.ID,
		ClassID:           uuid.NullUUID{UUID: classID, Valid: true},
		ParentPhoneNumber: req.ParentNumber,
		Status:            "active",
		SchoolID:          school,
	})
	if err != nil {
		http.Error(w, "failed to create student record", http.StatusInternalServerError)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id,must_change_password) VALUES($1,TRUE) ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE,updated_at=NOW()`, user.ID); err != nil {
		http.Error(w, "failed to prepare student account", http.StatusInternalServerError)
		return
	}
	if err := qtx.AssignAllClassUnitsToStudent(r.Context(), student.ID); err != nil {
		http.Error(w, "failed to assign class units", http.StatusInternalServerError)
		return
	}
	var activeTermID uuid.UUID
	termErr := tx.QueryRowContext(r.Context(), `SELECT id FROM terms WHERE status='active' AND school_id=$1 ORDER BY start_date DESC LIMIT 1`, school).Scan(&activeTermID)
	if termErr != nil && !errors.Is(termErr, sql.ErrNoRows) {
		http.Error(w, "failed to prepare student invoice", http.StatusInternalServerError)
		return
	}
	if termErr == nil {
		if _, err := issueInvoiceTx(r.Context(), tx, school, student.ID, classID, activeTermID); err != nil {
			log.Printf("create student active-term invoice: %v", err)
			http.Error(w, "failed to create active-term invoice", http.StatusInternalServerError)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to complete registration", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "student.create", "student", student.ID.String(), map[string]any{
		"name": req.Name, "classId": classID.String(), "admissionNumber": student.AdmissionNumber,
	})
	writeJSONStatus(w, http.StatusCreated, struct {
		database.Student
		DefaultPassword string `json:"defaultPassword"`
	}{Student: student, DefaultPassword: password})
}

func (h *Apiconfig) SearchStudentsByClass(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	classID, err := uuid.Parse(r.PathValue("classId"))
	if err != nil {
		http.Error(w, "invalid class ID", http.StatusBadRequest)
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	students, err := h.DB.SearchStudentsByClass(r.Context(), database.SearchStudentsByClassParams{
		ClassID:  uuid.NullUUID{UUID: classID, Valid: true},
		SchoolID: school,
		Search:   search,
	})
	if err != nil {
		http.Error(w, "failed to search students", http.StatusInternalServerError)
		return
	}
	writeJSON(w, students)
}

func (h *Apiconfig) GetAllStudents(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	type StudentResponse struct {
		ID                uuid.UUID  `json:"id"`
		StudentName       string     `json:"studentName"`
		ClassID           *uuid.UUID `json:"classId"`
		ClassName         string     `json:"className"`
		AdmissionNumber   string     `json:"admissionNumber"`
		ParentPhoneNumber string     `json:"parentPhoneNumber"`
		Status            string     `json:"status"`
	}
	students, err := h.DB.GetAllStudents(r.Context(), school)
	if err != nil {
		log.Printf("GetAllStudents failed: %v", err)
		http.Error(w, "failed to get students", http.StatusInternalServerError)
		return
	}
	response := make([]StudentResponse, 0, len(students))
	for _, student := range students {
		className := ""
		var classID *uuid.UUID
		if student.ClassName.Valid {
			className = student.ClassName.String
		}
		if student.ClassID.Valid {
			id := student.ClassID.UUID
			classID = &id
		}
		response = append(response, StudentResponse{
			ID:                student.ID,
			StudentName:       student.StudentName,
			ClassID:           classID,
			ClassName:         className,
			AdmissionNumber:   student.AdmissionNumber,
			ParentPhoneNumber: student.ParentPhoneNumber,
			Status:            student.Status,
		})
	}
	writeJSON(w, response)
}

func (h *Apiconfig) GetStudentsPage(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	pageSize, err := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if err != nil || pageSize < 1 {
		pageSize = 25
	}
	if pageSize > 100 {
		pageSize = 100
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	pattern := "%" + search + "%"
	var classID uuid.NullUUID
	if rawClassID := strings.TrimSpace(r.URL.Query().Get("classId")); rawClassID != "" {
		parsed, parseErr := uuid.Parse(rawClassID)
		if parseErr != nil {
			http.Error(w, "invalid classId", http.StatusBadRequest)
			return
		}
		classID = uuid.NullUUID{UUID: parsed, Valid: true}
	}
	countQuery := `
		SELECT COUNT(*)
		FROM students s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN classes c ON c.id = s.class_id
		WHERE s.school_id = $1`
	countArgs := []any{school}
	if classID.Valid {
		countArgs = append(countArgs, classID.UUID)
		countQuery += fmt.Sprintf(" AND s.class_id = $%d", len(countArgs))
	}
	if search != "" {
		countArgs = append(countArgs, pattern)
		placeholder := fmt.Sprintf("$%d", len(countArgs))
		countQuery += fmt.Sprintf(" AND (u.name ILIKE %s OR s.admission_number ILIKE %s OR c.name ILIKE %s)", placeholder, placeholder, placeholder)
	}
	var total int
	if err := h.DBConn.QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
		http.Error(w, "could not count students", http.StatusInternalServerError)
		return
	}
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages == 0 {
		page = 1
	} else if page > totalPages {
		page = totalPages
	}
	type studentRow struct {
		ID                uuid.UUID  `json:"id"`
		StudentName       string     `json:"studentName"`
		ClassID           *uuid.UUID `json:"classId"`
		ClassName         string     `json:"className"`
		AdmissionNumber   string     `json:"admissionNumber"`
		ParentPhoneNumber string     `json:"parentPhoneNumber"`
		Status            string     `json:"status"`
	}
	offset := (page - 1) * pageSize
	listQuery := `
		SELECT s.id, u.name, s.class_id, COALESCE(c.name, ''),
		       s.admission_number, s.parent_phone_number, s.status
		FROM students s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN classes c ON c.id = s.class_id
		WHERE s.school_id = $1`
	listArgs := []any{school}
	if classID.Valid {
		listArgs = append(listArgs, classID.UUID)
		listQuery += fmt.Sprintf(" AND s.class_id = $%d", len(listArgs))
	}
	if search != "" {
		listArgs = append(listArgs, pattern)
		placeholder := fmt.Sprintf("$%d", len(listArgs))
		listQuery += fmt.Sprintf(" AND (u.name ILIKE %s OR s.admission_number ILIKE %s OR c.name ILIKE %s)", placeholder, placeholder, placeholder)
	}
	listArgs = append(listArgs, pageSize, offset)
	listQuery += fmt.Sprintf(" ORDER BY s.created_at DESC, s.id LIMIT $%d OFFSET $%d", len(listArgs)-1, len(listArgs))
	rows, err := h.DBConn.QueryContext(r.Context(), listQuery, listArgs...)
	if err != nil {
		http.Error(w, "could not load students", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	items := make([]studentRow, 0, pageSize)
	for rows.Next() {
		var item studentRow
		var classID uuid.NullUUID
		if err := rows.Scan(&item.ID, &item.StudentName, &classID, &item.ClassName, &item.AdmissionNumber, &item.ParentPhoneNumber, &item.Status); err != nil {
			http.Error(w, "could not read student records", http.StatusInternalServerError)
			return
		}
		if classID.Valid {
			item.ClassID = &classID.UUID
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "could not read student records", http.StatusInternalServerError)
		return
	}
	writeJSON(w, struct {
		Items      []studentRow `json:"items"`
		Total      int          `json:"total"`
		Page       int          `json:"page"`
		PageSize   int          `json:"pageSize"`
		TotalPages int          `json:"totalPages"`
	}{items, total, page, pageSize, totalPages})
}

func (h *Apiconfig) GetStudent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student ID", http.StatusBadRequest)
		return
	}
	student, err := h.DB.GetStudent(r.Context(), database.GetStudentParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "student not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to get the student", http.StatusInternalServerError)
		return
	}
	writeJSON(w, student)
}

func (h *Apiconfig) UpdateStudent(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		ClassId string `json:"classId"`
		Status  string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cid, err := uuid.Parse(req.ClassId)
	if err != nil {
		http.Error(w, "invalid class ID", http.StatusBadRequest)
		return
	}
	switch req.Status {
	case "active", "inactive", "graduated", "transferred":
	default:
		http.Error(w, "invalid student status", http.StatusBadRequest)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid student ID", http.StatusBadRequest)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update student", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	var oldClassID uuid.NullUUID
	err = tx.QueryRowContext(r.Context(), `SELECT class_id FROM students WHERE id=$1 AND school_id=$2`, id, school).Scan(&oldClassID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "student not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not update student", http.StatusInternalServerError)
		return
	}
	var classExists bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM classes WHERE id=$1 AND school_id=$2)`, cid, school).Scan(&classExists); err != nil || !classExists {
		http.Error(w, "class not found in your school", http.StatusBadRequest)
		return
	}
	classChanged := !oldClassID.Valid || oldClassID.UUID != cid
	if classChanged {
		hasFees, err := classHasFeeTemplate(r.Context(), tx, cid, school)
		if err != nil {
			http.Error(w, "could not verify the class fee template", http.StatusInternalServerError)
			return
		}
		if !hasFees {
			http.Error(w, "cannot assign a student: this class needs an active fee template with at least one fee item", http.StatusConflict)
			return
		}
	}
	qtx := h.DB.WithTx(tx)
	student, err := qtx.UpdateStudent(r.Context(), database.UpdateStudentParams{
		ID:       id,
		ClassID:  uuid.NullUUID{UUID: cid, Valid: true},
		Status:   req.Status,
		SchoolID: school,
	})
	if err != nil {
		http.Error(w, "failed to update student", http.StatusInternalServerError)
		return
	}
	if classChanged && req.Status == "active" {
		var termID uuid.UUID
		termErr := tx.QueryRowContext(r.Context(), `SELECT id FROM terms WHERE status='active' AND school_id=$1 ORDER BY start_date DESC LIMIT 1`, school).Scan(&termID)
		if termErr != nil && !errors.Is(termErr, sql.ErrNoRows) {
			http.Error(w, "student class updated but invoice term could not be found", http.StatusInternalServerError)
			return
		}
		if termErr == nil {
			if _, err := issueInvoiceTx(r.Context(), tx, school, id, cid, termID); err != nil {
				log.Printf("issue invoice after student class change: student=%s class=%s: %v", id, cid, err)
				http.Error(w, "student class updated but invoice could not be issued", http.StatusInternalServerError)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to save student", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "student.update", "student", id.String(), map[string]any{"classId": cid.String(), "status": req.Status})
	writeJSON(w, student)
}

func classHasFeeTemplate(ctx context.Context, tx *sql.Tx, classID, schoolID uuid.UUID) (bool, error) {
	var hasFees bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM fee_templates template
			WHERE template.class_id=$1
			  AND template.school_id=$2
			  AND template.active=TRUE
			  AND EXISTS (
				SELECT 1 FROM fee_template_items item
				WHERE item.fee_template_id=template.id
			  )
		)`, classID, schoolID).Scan(&hasFees)
	return hasFees, err
}

// keep encoding/json referenced for older helper usage
var _ = json.Marshal
