package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

func (h *Apiconfig) CreateTeacherAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string `json:"name"`
		PhoneNumber    string `json:"phoneNumber"`
		EmployeeNumber string `json:"employeeNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.PhoneNumber = strings.TrimSpace(req.PhoneNumber)
	req.EmployeeNumber = strings.TrimSpace(req.EmployeeNumber)
	if req.Name == "" || req.PhoneNumber == "" || req.EmployeeNumber == "" {
		http.Error(w, "name, phone number, and employee number are required", http.StatusBadRequest)
		return
	}
	if _, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	password := defaultStudentPassword()
	if !auth.IsStrongPassword(password) {
		http.Error(w, "DEFAULT_STUDENT_PASSWORD must meet the password policy", http.StatusInternalServerError)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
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
		PasswordHash: string(hash),
		Role:         "teacher",
	})
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.Constraint == "users_phone_number_key" {
			http.Error(w, "phone number is already assigned to another account", http.StatusConflict)
			return
		}
		http.Error(w, "failed to create teacher login account", http.StatusInternalServerError)
		return
	}
	teacher, err := queries.CreateTeacher(r.Context(), database.CreateTeacherParams{
		UserID:         user.ID,
		EmployeeNumber: req.EmployeeNumber,
		Status:         "active",
	})
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.Constraint == "teachers_employee_number_key" {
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
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":              teacher.ID,
		"teacherName":     req.Name,
		"phoneNumber":     req.PhoneNumber,
		"employeeNumber":  teacher.EmployeeNumber,
		"defaultPassword": password,
	})
}

func (h *Apiconfig) CreateTeacher(w http.ResponseWriter, r *http.Request) {
	type Request struct {
		UserID         string `json:"userId"`
		EmployeeNumber string `json:"employeeNumber"`
		Status         string `json:"status"`
	}
	var req Request
	json.NewDecoder(r.Body).Decode(&req)
	id, _ := uuid.Parse(req.UserID)
	teacher, err := h.DB.CreateTeacher(r.Context(), database.CreateTeacherParams{
		UserID:         id,
		EmployeeNumber: req.EmployeeNumber,
		Status:         req.Status,
	})

	if err != nil {
		http.Error(w, "failed to create a teacher", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(teacher)
}

func (h *Apiconfig) GetAllTeachers(w http.ResponseWriter, r *http.Request) {
	teachers, err := h.DB.GetAllTeachers(r.Context())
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

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func (h *Apiconfig) GetTeacher(w http.ResponseWriter, r *http.Request) {
	idstr := r.PathValue("id")
	id, err := uuid.Parse(idstr)
	if err != nil {
		http.Error(w, "invalid teacher ID", http.StatusBadRequest)
		return
	}
	teacher, err := h.DB.GetTeacher(r.Context(), id)
	if err != nil {
		http.Error(w, "failed to get the teacher", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teacher)
}

func (h *Apiconfig) UpdateTeacher(w http.ResponseWriter, r *http.Request) {
	type Request struct {
		Id     string `json:"id"`
		Status string `json:"status"`
	}
	req := Request{}
	json.NewDecoder(r.Body).Decode(&req)
	id, _ := uuid.Parse(req.Id)
	teacher, err := h.DB.UpdateTeacher(r.Context(), database.UpdateTeacherParams{
		ID:     id,
		Status: req.Status,
	})
	if err != nil {
		http.Error(w, "failed to update teacher", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teacher)
}
