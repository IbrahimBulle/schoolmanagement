package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateTeacherAccount(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		Name           string `json:"name"`
		PhoneNumber    string `json:"phoneNumber"`
		EmployeeNumber string `json:"employeeNumber"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	req.EmployeeNumber = strings.TrimSpace(req.EmployeeNumber)
	if req.Name == "" || req.PhoneNumber == "" || req.EmployeeNumber == "" {
		http.Error(w, "name, phone number, and employee number are required", http.StatusBadRequest)
		return
	}
	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", http.StatusInternalServerError)
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		http.Error(w, "failed to create teacher account", http.StatusInternalServerError)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "failed to create teacher account", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	queries := h.DB.WithTx(tx)
	user, err := queries.CreateUser(r.Context(), database.CreateUserParams{
		Name:         req.Name,
		PhoneNumber:  sql.NullString{String: req.PhoneNumber, Valid: true},
		PasswordHash: hash,
		Role:         "teacher",
		SchoolID:     uuid.NullUUID{UUID: school, Valid: true},
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "phone number is already assigned to another account in this school", http.StatusConflict)
			return
		}
		http.Error(w, "failed to create teacher login account", http.StatusInternalServerError)
		return
	}
	teacher, err := queries.CreateTeacher(r.Context(), database.CreateTeacherParams{
		UserID:         user.ID,
		EmployeeNumber: req.EmployeeNumber,
		Status:         "active",
		SchoolID:       school,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "employee number is already assigned to another teacher", http.StatusConflict)
			return
		}
		http.Error(w, "failed to create teacher profile", http.StatusInternalServerError)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_password_state(user_id, must_change_password) VALUES($1, TRUE) ON CONFLICT(user_id) DO UPDATE SET must_change_password=TRUE, updated_at=NOW()`, user.ID); err != nil {
		http.Error(w, "failed to finish teacher account setup", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "failed to finish teacher account setup", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "teacher.create", "teacher", teacher.ID.String(), map[string]any{"name": req.Name, "employeeNumber": req.EmployeeNumber})
	writeJSONStatus(w, http.StatusCreated, map[string]any{
		"id":              teacher.ID,
		"userId":          user.ID,
		"teacherName":     req.Name,
		"phoneNumber":     req.PhoneNumber,
		"employeeNumber":  teacher.EmployeeNumber,
		"defaultPassword": password,
	})
}

// CreateTeacher links an existing user to a teacher profile.
func (h *Apiconfig) CreateTeacher(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		UserID         string `json:"userId"`
		EmployeeNumber string `json:"employeeNumber"`
		Status         string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id, err := uuid.Parse(req.UserID)
	if err != nil {
		http.Error(w, "invalid userId", http.StatusBadRequest)
		return
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "inactive" {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}
	var exists bool
	if err := h.DBConn.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND school_id=$2 AND role='teacher')`, id, school).Scan(&exists); err != nil || !exists {
		http.Error(w, "teacher user not found in your school", http.StatusBadRequest)
		return
	}
	teacher, err := h.DB.CreateTeacher(r.Context(), database.CreateTeacherParams{
		UserID:         id,
		EmployeeNumber: strings.TrimSpace(req.EmployeeNumber),
		Status:         status,
		SchoolID:       school,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			http.Error(w, "teacher profile or employee number already exists", http.StatusConflict)
			return
		}
		http.Error(w, "failed to create a teacher", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "teacher.create_profile", "teacher", teacher.ID.String(), nil)
	writeJSONStatus(w, http.StatusCreated, teacher)
}

func (h *Apiconfig) GetAllTeachers(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	teachers, err := h.DB.GetAllTeachers(r.Context(), school)
	if err != nil {
		http.Error(w, "failed to get teachers", http.StatusInternalServerError)
		return
	}
	type TeacherResponse struct {
		ID             uuid.UUID `json:"id"`
		UserID         uuid.UUID `json:"userId"`
		TeacherName    string    `json:"teacherName"`
		PhoneNumber    string    `json:"phoneNumber"`
		EmployeeNumber string    `json:"employeeNumber"`
		Status         string    `json:"status"`
	}
	response := make([]TeacherResponse, 0, len(teachers))
	for _, teacher := range teachers {
		response = append(response, TeacherResponse{
			ID:             teacher.ID,
			UserID:         teacher.UserID,
			TeacherName:    teacher.TeacherName,
			PhoneNumber:    teacher.PhoneNumber,
			EmployeeNumber: teacher.EmployeeNumber,
			Status:         teacher.Status,
		})
	}
	writeJSON(w, response)
}

func (h *Apiconfig) GetTeacher(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid teacher ID", http.StatusBadRequest)
		return
	}
	teacher, err := h.DB.GetTeacher(r.Context(), database.GetTeacherParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "teacher not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to get the teacher", http.StatusInternalServerError)
		return
	}
	writeJSON(w, teacher)
}

func (h *Apiconfig) UpdateTeacher(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid teacher ID", http.StatusBadRequest)
		return
	}
	var req struct {
		Id     string `json:"id"`
		Status string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Status != "active" && req.Status != "inactive" {
		http.Error(w, "status must be active or inactive", http.StatusBadRequest)
		return
	}
	teacher, err := h.DB.UpdateTeacher(r.Context(), database.UpdateTeacherParams{ID: id, Status: req.Status, SchoolID: school})
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			http.Error(w, "teacher not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to update teacher", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "teacher.update", "teacher", id.String(), map[string]any{"status": req.Status})
	writeJSON(w, teacher)
}
