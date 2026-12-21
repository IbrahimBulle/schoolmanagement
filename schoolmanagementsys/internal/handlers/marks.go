package handlers

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateMark(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	unitID, err := uuid.Parse(r.PathValue("unitid"))
	if err != nil {
		http.Error(w, "invalid unit ID", http.StatusBadRequest)
		return
	}
	teacher, err := teacherByUserID(h, r)
	if err != nil {
		http.Error(w, "teacher record not found", http.StatusForbidden)
		return
	}
	var req struct {
		StudentID uuid.UUID `json:"studentId"`
		TermID    uuid.UUID `json:"termId"`
		Score     string    `json:"score"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.StudentID == uuid.Nil || req.TermID == uuid.Nil {
		http.Error(w, "studentId and termId are required", http.StatusBadRequest)
		return
	}
	mark, err := h.DB.CreateMarkForTeacher(r.Context(), database.CreateMarkForTeacherParams{
		TeacherID: teacher.ID,
		StudentID: req.StudentID,
		UnitID:    unitID,
		TermID:    req.TermID,
		Score:     req.Score,
		SchoolID:  school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "you are not assigned to this class and subject, or the student/term is not valid", http.StatusForbidden)
			return
		}
		http.Error(w, "could not save mark; score must be between 0 and 100 and the mark must not already exist in a non-rejected state", http.StatusBadRequest)
		return
	}
	writeJSONStatus(w, http.StatusCreated, mark)
}

func (h *Apiconfig) GetMark(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid mark ID", http.StatusBadRequest)
		return
	}
	mark, err := h.DB.GetMark(r.Context(), database.GetMarkParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "mark not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to get mark", http.StatusInternalServerError)
		return
	}
	writeJSON(w, mark)
}

func (h *Apiconfig) GetAllMarks(w http.ResponseWriter, r *http.Request) {
	marks, err := h.DB.GetAllMarks(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "failed to get marks", http.StatusInternalServerError)
		return
	}
	type MarkResponse struct {
		ID          uuid.UUID `json:"id"`
		StudentName string    `json:"studentName"`
		UnitName    string    `json:"unitName"`
		TermName    string    `json:"termName"`
		TermID      uuid.UUID `json:"termId"`
		ClassID     string    `json:"classId"`
		ClassName   string    `json:"className"`
		Score       string    `json:"score"`
		Status      string    `json:"status"`
	}
	response := make([]MarkResponse, 0, len(marks))
	for _, mark := range marks {
		response = append(response, MarkResponse{
			ID:          mark.ID,
			StudentName: mark.StudentName,
			UnitName:    mark.UnitName,
			TermName:    mark.TermName,
			TermID:      mark.TermID,
			ClassID:     mark.ClassID,
			ClassName:   mark.ClassName,
			Score:       mark.Score,
			Status:      mark.Status,
		})
	}
	writeJSON(w, response)
}

func (h *Apiconfig) GetMarksByStudent(w http.ResponseWriter, r *http.Request) {
	studentID, err := uuid.Parse(r.PathValue("student_id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	marks, err := h.DB.GetMarksByStudent(r.Context(), database.GetMarksByStudentParams{StudentID: studentID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "failed to load marks", http.StatusInternalServerError)
		return
	}
	writeJSON(w, marks)
}

func (h *Apiconfig) GetMarksByStudentAndTerm(w http.ResponseWriter, r *http.Request) {
	studentID, err := uuid.Parse(r.PathValue("student_id"))
	if err != nil {
		http.Error(w, "invalid student id", http.StatusBadRequest)
		return
	}
	termID, err := uuid.Parse(r.URL.Query().Get("term_id"))
	if err != nil {
		http.Error(w, "invalid term id", http.StatusBadRequest)
		return
	}
	marks, err := h.DB.GetMarksByStudentAndTerm(r.Context(), database.GetMarksByStudentAndTermParams{
		StudentID: studentID,
		TermID:    termID,
		SchoolID:  schoolID(r),
	})
	if err != nil {
		http.Error(w, "failed to load marks", http.StatusInternalServerError)
		return
	}
	writeJSON(w, marks)
}

func (h *Apiconfig) GetMarksByClass(w http.ResponseWriter, r *http.Request) {
	classID, err := uuid.Parse(r.PathValue("class_id"))
	if err != nil {
		http.Error(w, "invalid class id", http.StatusBadRequest)
		return
	}
	marks, err := h.DB.GetMarksByClass(r.Context(), database.GetMarksByClassParams{ClassID: classID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "failed to load marks", http.StatusInternalServerError)
		return
	}
	writeJSON(w, marks)
}

func (h *Apiconfig) GetMarksByClassAndTerm(w http.ResponseWriter, r *http.Request) {
	classID, err := uuid.Parse(r.PathValue("class_id"))
	if err != nil {
		http.Error(w, "invalid class id", http.StatusBadRequest)
		return
	}
	termID, err := uuid.Parse(r.URL.Query().Get("term_id"))
	if err != nil {
		http.Error(w, "invalid term id", http.StatusBadRequest)
		return
	}
	marks, err := h.DB.GetMarksByClassAndTerm(r.Context(), database.GetMarksByClassAndTermParams{ClassID: classID, TermID: termID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "failed to load marks", http.StatusInternalServerError)
		return
	}
	writeJSON(w, marks)
}

func (h *Apiconfig) GetMarksByTeachingAssignment(w http.ResponseWriter, r *http.Request) {
	assignmentID, err := uuid.Parse(r.PathValue("Assignment_id"))
	if err != nil {
		http.Error(w, "invalid assignment id", http.StatusBadRequest)
		return
	}
	marks, err := h.DB.GetMarksByTeachingAssignment(r.Context(), database.GetMarksByTeachingAssignmentParams{TeachingAssignmentID: assignmentID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "failed to load marks", http.StatusInternalServerError)
		return
	}
	writeJSON(w, marks)
}

// ReviewClassMarks approves or rejects every pending mark of one class
// (optionally for one term) in a single request.
func (h *Apiconfig) ReviewClassMarks(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		ClassID string `json:"classId"`
		TermID  string `json:"termId"`
		Status  string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	classID, err := uuid.Parse(req.ClassID)
	if err != nil {
		http.Error(w, "valid classId is required", http.StatusBadRequest)
		return
	}
	if req.Status != "approved" && req.Status != "rejected" {
		http.Error(w, "status must be approved or rejected", http.StatusBadRequest)
		return
	}
	termID := uuid.NullUUID{}
	if req.TermID != "" {
		parsed, parseErr := uuid.Parse(req.TermID)
		if parseErr != nil {
			http.Error(w, "invalid termId", http.StatusBadRequest)
			return
		}
		termID = uuid.NullUUID{UUID: parsed, Valid: true}
	}
	var approvedAt any
	if req.Status == "approved" {
		approvedAt = userID(r)
	} else {
		approvedAt = nil
	}
	_ = approvedAt
	var result sql.Result
	if req.Status == "approved" {
		result, err = h.DBConn.ExecContext(r.Context(), `
			UPDATE marks m SET status='approved', approved_by=$3, approved_at=NOW()
			FROM students s
			WHERE m.student_id=s.id AND s.class_id=$1 AND m.school_id=$2 AND m.status='pending'
			  AND ($4::uuid IS NULL OR m.term_id=$4::uuid)`, classID, school, userID(r), termID)
	} else {
		result, err = h.DBConn.ExecContext(r.Context(), `
			UPDATE marks m SET status='rejected', approved_by=$3, approved_at=NULL
			FROM students s
			WHERE m.student_id=s.id AND s.class_id=$1 AND m.school_id=$2 AND m.status='pending'
			  AND ($4::uuid IS NULL OR m.term_id=$4::uuid)`, classID, school, userID(r), termID)
	}
	if err != nil {
		http.Error(w, "failed to review class marks", http.StatusInternalServerError)
		return
	}
	affected, _ := result.RowsAffected()
	h.audit(r, school, "mark.review_class", "class", classID.String(), map[string]any{"status": req.Status, "termId": req.TermID, "marks": affected})
	writeJSON(w, map[string]any{"updated": affected, "status": req.Status})
}

func (h *Apiconfig) UpdateMarkStatus(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	markID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid mark ID", http.StatusBadRequest)
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Status != "approved" && req.Status != "rejected" && req.Status != "pending" {
		http.Error(w, "status must be approved, rejected or pending", http.StatusBadRequest)
		return
	}
	mark, err := h.DB.UpdateMarkStatus(r.Context(), database.UpdateMarkStatusParams{
		ID:       markID,
		Status:   req.Status,
		Column3:  userID(r),
		SchoolID: school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "mark not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to update mark status", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "mark.status", "mark", markID.String(), map[string]any{"status": req.Status})
	writeJSON(w, mark)
}

func (h *Apiconfig) UpdateMark(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	markID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid mark id", http.StatusBadRequest)
		return
	}
	var req struct {
		Score string `json:"score"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	mark, err := h.DB.UpdateMarkForTeacher(r.Context(), database.UpdateMarkForTeacherParams{
		Score:    req.Score,
		MarkID:   markID,
		UserID:   userID(r),
		SchoolID: school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "mark not found or you cannot edit this mark", http.StatusForbidden)
			return
		}
		http.Error(w, "could not update mark; score must be between 0 and 100", http.StatusBadRequest)
		return
	}
	writeJSON(w, mark)
}

func (h *Apiconfig) DeleteMark(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	markID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid mark id", http.StatusBadRequest)
		return
	}
	if err := h.DB.DeleteMark(r.Context(), database.DeleteMarkParams{ID: markID, SchoolID: school}); err != nil {
		http.Error(w, "failed to delete mark", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "mark.delete", "mark", markID.String(), nil)
	w.WriteHeader(http.StatusNoContent)
}
