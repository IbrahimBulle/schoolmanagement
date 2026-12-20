package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func teacherByUserID(h *Apiconfig, r *http.Request) (database.Teacher, error) {
	return h.DB.GetTeacherByUserID(r.Context(), userID(r))
}

func (h *Apiconfig) GetTeacherByUserID(w http.ResponseWriter, r *http.Request) {
	teacher, err := teacherByUserID(h, r)
	if err != nil {
		http.Error(w, "teacher record not found", http.StatusNotFound)
		return
	}
	writeJSON(w, teacher)
}

func (h *Apiconfig) GetMyTeachingAssignments(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT ta.id, ta.class_id, c.name, ta.unit_id, u.name
		FROM teaching_assignments ta
		JOIN teachers t ON t.id=ta.teacher_id
		JOIN classes c ON c.id=ta.class_id
		JOIN units u ON u.id=ta.unit_id
		WHERE t.user_id=$1 AND ta.school_id=$2
		ORDER BY c.name, u.name`, userID(r), school)
	if err != nil {
		http.Error(w, "could not load assignments", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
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
			http.Error(w, "could not read assignments", http.StatusInternalServerError)
			return
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "could not read assignments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, assignments)
}

func (h *Apiconfig) GetMyAssignmentMarks(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	assignmentID, err := uuid.Parse(r.PathValue("assignment_id"))
	if err != nil {
		http.Error(w, "invalid assignment ID", http.StatusBadRequest)
		return
	}
	var termID uuid.UUID
	termErr := h.DBConn.QueryRowContext(r.Context(), `SELECT id FROM terms WHERE status='active' AND school_id=$1 ORDER BY start_date DESC LIMIT 1`, school).Scan(&termID)
	if termErr != nil {
		if errors.Is(termErr, sql.ErrNoRows) {
			http.Error(w, "active term not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not load active term", http.StatusInternalServerError)
		return
	}
	rows, err := h.DBConn.QueryContext(r.Context(), `
		SELECT m.id, m.student_id, u.name, s.admission_number, m.score, m.status, m.submitted_at
		FROM marks m
		JOIN students s ON s.id=m.student_id
		JOIN users u ON u.id=s.user_id
		JOIN teaching_assignments ta ON ta.id=m.teaching_assignment_id
		JOIN teachers t ON t.id=ta.teacher_id
		WHERE ta.id=$1 AND t.user_id=$2 AND m.term_id=$3 AND ta.school_id=$4 AND m.school_id=$4
		ORDER BY u.name`, assignmentID, userID(r), termID, school)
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
	writeJSON(w, marks)
}

func (h *Apiconfig) GetMyAssignedClasses(w http.ResponseWriter, r *http.Request) {
	classes, err := h.DB.GetTeacherClassesByUserID(r.Context(), database.GetTeacherClassesByUserIDParams{
		UserID:   userID(r),
		SchoolID: schoolID(r),
	})
	if err != nil {
		http.Error(w, "could not load classes", http.StatusInternalServerError)
		return
	}
	writeJSON(w, classes)
}

func (h *Apiconfig) GetStudentsInMyAssignedClass(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	classID, err := uuid.Parse(r.PathValue("classid"))
	if err != nil {
		http.Error(w, "invalid class id", http.StatusBadRequest)
		return
	}
	students, err := h.DB.GetStudentsInMyAssignedClass(r.Context(), database.GetStudentsInMyAssignedClassParams{
		UserID:   userID(r),
		ClassID:  uuid.NullUUID{UUID: classID, Valid: true},
		SchoolID: school,
	})
	if err != nil {
		http.Error(w, "could not load students", http.StatusInternalServerError)
		return
	}
	writeJSON(w, students)
}

func (h *Apiconfig) GetStudentsInMyAssignedUnit(w http.ResponseWriter, r *http.Request) {
	unitID, err := uuid.Parse(r.PathValue("unitid"))
	if err != nil {
		http.Error(w, "invalid unit id", http.StatusBadRequest)
		return
	}
	students, err := h.DB.GetStudentsInMyAssignedUnit(r.Context(), database.GetStudentsInMyAssignedUnitParams{
		UserID: userID(r),
		UnitID: unitID,
	})
	if err != nil {
		http.Error(w, "could not load students", http.StatusInternalServerError)
		return
	}
	writeJSON(w, students)
}
