package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/auth"
	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) GetTeacherByUserID(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	teacher, err := h.DB.GetTeacherByUserID(r.Context(), userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teacher)
}

func (h *Apiconfig) GetMyTeachingAssignments(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT ta.id, ta.class_id, c.name, ta.unit_id, u.name
		FROM teaching_assignments ta
		JOIN teachers t ON t.id=ta.teacher_id
		JOIN classes c ON c.id=ta.class_id
		JOIN units u ON u.id=ta.unit_id
		WHERE t.user_id=$1
		ORDER BY c.name, u.name`, userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type Assignment struct {
		ID        uuid.UUID `json:"id"`
		ClassID   uuid.UUID `json:"classId"`
		ClassName string    `json:"className"`
		UnitID    uuid.UUID `json:"unitId"`
		UnitName  string    `json:"unitName"`
	}
	assignments := make([]Assignment, 0)
	for rows.Next() {
		var a Assignment
		if err := rows.Scan(&a.ID, &a.ClassID, &a.ClassName, &a.UnitID, &a.UnitName); err != nil {
			rows.Close()
			http.Error(w, "could not read assignments", http.StatusInternalServerError)
			return
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "could not read assignments", http.StatusInternalServerError)
		return
	}
	rows.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(assignments)
}

func (h *Apiconfig) GetMyAssignmentMarks(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	assignmentID, err := uuid.Parse(r.PathValue("assignment_id"))
	if err != nil {
		http.Error(w, "invalid assignment ID", http.StatusBadRequest)
		return
	}
	termID, err := h.DB.GetActiveTermID(r.Context())
	if err != nil {
		http.Error(w, "active term not found", http.StatusNotFound)
		return
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT m.id, m.student_id, u.name, s.admission_number, m.score, m.status, m.submitted_at
		FROM marks m
		JOIN students s ON s.id=m.student_id
		JOIN users u ON u.id=s.user_id
		JOIN teaching_assignments ta ON ta.id=m.teaching_assignment_id
		JOIN teachers t ON t.id=ta.teacher_id
		WHERE ta.id=$1 AND t.user_id=$2 AND m.term_id=$3
		ORDER BY u.name`, assignmentID, userID, termID)
	if err != nil {
		http.Error(w, "could not load marks", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type Mark struct {
		ID              uuid.UUID `json:"id"`
		StudentID       uuid.UUID `json:"studentId"`
		StudentName     string    `json:"studentName"`
		AdmissionNumber string    `json:"admissionNumber"`
		Score           string    `json:"score"`
		Status          string    `json:"status"`
		SubmittedAt     time.Time `json:"submittedAt"`
	}
	marks := make([]Mark, 0)
	for rows.Next() {
		var m Mark
		if err := rows.Scan(&m.ID, &m.StudentID, &m.StudentName, &m.AdmissionNumber, &m.Score, &m.Status, &m.SubmittedAt); err != nil {
			http.Error(w, "could not read marks", http.StatusInternalServerError)
			return
		}
		marks = append(marks, m)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "could not read marks", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(marks)
}
func (h *Apiconfig) GetMyAssignedClasses(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	classes, err := h.DB.GetTeacherClassesByUserID(r.Context(), userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(classes)

}

func (h *Apiconfig) GetStudentsInMyAssignedClass(w http.ResponseWriter, r *http.Request) {
	classId := r.PathValue("classid")
	classid, err := uuid.Parse(classId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)

	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	students, err := h.DB.GetStudentsInMyAssignedClass(r.Context(), database.GetStudentsInMyAssignedClassParams{
		UserID: userID,
		ClassID: uuid.NullUUID{
			UUID:  classid,
			Valid: true,
		},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(students)

}

func (h *Apiconfig) GetStudentsInMyAssignedUnit(w http.ResponseWriter, r *http.Request) {
	unitId := r.PathValue("unitid")
	unitid, err := uuid.Parse(unitId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	userID, ok := r.Context().Value(auth.UserIDKey).(uuid.UUID)

	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	students, err := h.DB.GetStudentsInMyAssignedUnit(r.Context(), database.GetStudentsInMyAssignedUnitParams{
		UserID: userID,
		UnitID: unitid,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(students)
}


