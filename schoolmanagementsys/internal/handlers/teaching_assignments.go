package handlers

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

func (h *Apiconfig) CreateTeachingAssignment(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	var req struct {
		TeacherId string `json:"teacherId"`
		ClassId   string `json:"classId"`
		UnitId    string `json:"unitId"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	teacherID, err := uuid.Parse(req.TeacherId)
	if err != nil {
		http.Error(w, "invalid teacherId", http.StatusBadRequest)
		return
	}
	classID, err := uuid.Parse(req.ClassId)
	if err != nil {
		http.Error(w, "invalid classId", http.StatusBadRequest)
		return
	}
	unitID, err := uuid.Parse(req.UnitId)
	if err != nil {
		http.Error(w, "invalid unitId", http.StatusBadRequest)
		return
	}
	existing, err := h.DB.GetTeachingAssignmentsByClass(r.Context(), database.GetTeachingAssignmentsByClassParams{ClassID: classID, SchoolID: school})
	if err != nil {
		http.Error(w, "could not verify teaching assignments", http.StatusInternalServerError)
		return
	}
	for _, assignment := range existing {
		if assignment.UnitID == unitID {
			http.Error(w, "this subject is already assigned to a teacher for the selected class", http.StatusConflict)
			return
		}
	}
	assigned, err := h.DB.CreateTeachingAssignment(r.Context(), database.CreateTeachingAssignmentParams{
		TeacherID: teacherID,
		ClassID:   classID,
		UnitID:    unitID,
		SchoolID:  school,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "teacher, class or unit not found in your school", http.StatusBadRequest)
			return
		}
		if isUniqueViolation(err) {
			http.Error(w, "this subject is already assigned to a teacher for the selected class", http.StatusConflict)
			return
		}
		http.Error(w, "could not create teaching assignment", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "assignment.create", "teaching_assignment", assigned.ID.String(), map[string]any{
		"teacherId": teacherID.String(), "classId": classID.String(), "unitId": unitID.String(),
	})
	writeJSONStatus(w, http.StatusCreated, assigned)
}

func (h *Apiconfig) GetAllTeachingAssignments(w http.ResponseWriter, r *http.Request) {
	assignments, err := h.DB.GetAllTeachingAssignments(r.Context(), schoolID(r))
	if err != nil {
		http.Error(w, "failed to load teaching assignments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, assignments)
}

func (h *Apiconfig) GetTeachingAssignment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("assignment_id"))
	if err != nil {
		http.Error(w, "invalid assignment id", http.StatusBadRequest)
		return
	}
	assignment, err := h.DB.GetTeachingAssignment(r.Context(), database.GetTeachingAssignmentParams{ID: id, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "assignment not found", http.StatusNotFound)
		return
	}
	writeJSON(w, assignment)
}

func (h *Apiconfig) GetTeachingAssignmentsByTeacher(w http.ResponseWriter, r *http.Request) {
	teacherID, err := uuid.Parse(r.PathValue("teacher_id"))
	if err != nil {
		http.Error(w, "invalid teacher id", http.StatusBadRequest)
		return
	}
	assignments, err := h.DB.GetTeachingAssignmentsByTeacher(r.Context(), database.GetTeachingAssignmentsByTeacherParams{TeacherID: teacherID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "failed to load assignments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, assignments)
}

func (h *Apiconfig) GetTeachingAssignmentsByClass(w http.ResponseWriter, r *http.Request) {
	classID, err := uuid.Parse(r.PathValue("class_id"))
	if err != nil {
		http.Error(w, "invalid class id", http.StatusBadRequest)
		return
	}
	assignments, err := h.DB.GetTeachingAssignmentsByClass(r.Context(), database.GetTeachingAssignmentsByClassParams{ClassID: classID, SchoolID: schoolID(r)})
	if err != nil {
		http.Error(w, "failed to load assignments", http.StatusInternalServerError)
		return
	}
	writeJSON(w, assignments)
}

func (h *Apiconfig) DeleteTeachingAssignment(w http.ResponseWriter, r *http.Request) {
	school := schoolID(r)
	id, err := uuid.Parse(r.PathValue("assignment_id"))
	if err != nil {
		http.Error(w, "invalid assignment id", http.StatusBadRequest)
		return
	}
	if err := h.DB.DeleteTeachingAssignment(r.Context(), database.DeleteTeachingAssignmentParams{ID: id, SchoolID: school}); err != nil {
		if isForeignKeyViolation(err) {
			http.Error(w, "cannot remove this teaching assignment because it has recorded marks", http.StatusConflict)
			return
		}
		http.Error(w, "could not delete assignment", http.StatusInternalServerError)
		return
	}
	h.audit(r, school, "assignment.delete", "teaching_assignment", id.String(), nil)
	w.WriteHeader(http.StatusNoContent)
}
