package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func (h *Apiconfig) CreateTeachingAssignment(w http.ResponseWriter, r *http.Request) {
	type Request struct {
		TeacherId string `json:"teacherId"`
		ClassId   string `json:"classId"`
		UnitId    string `json:"unitId"`
	}

	var req Request
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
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
	existingAssignments, err := h.DB.GetTeachingAssignmentsByClass(r.Context(), classID)
	if err != nil {
		http.Error(w, "could not verify teaching assignments", http.StatusInternalServerError)
		return
	}
	for _, existing := range existingAssignments {
		if existing.UnitID == unitID {
			http.Error(w, "this subject is already assigned to a teacher for the selected class", http.StatusConflict)
			return
		}
	}
	assigned, err := h.DB.CreateTeachingAssignment(r.Context(), database.CreateTeachingAssignmentParams{
		TeacherID: teacherID,
		ClassID:   classID,
		UnitID:    unitID,
	})
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.Constraint == "teaching_assignments_class_id_unit_id_key" {
			http.Error(w, "this subject is already assigned to a teacher for the selected class", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(assigned)

}

func (h *Apiconfig) GetAllTeachingAssignments(w http.ResponseWriter, r *http.Request) {
	teachingAssignments, err := h.DB.GetAllTeachingAssignments(r.Context())
	if err != nil {
		log.Printf("GetAllTeachingAssignments failed: %v", err)
		http.Error(w, "failed to load teaching assignments", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teachingAssignments)

}

func (h *Apiconfig) GetTeachingAssignment(w http.ResponseWriter, r *http.Request) {
	assid := r.PathValue("assignment_id")
	asid, err := uuid.Parse(assid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	assignment, err := h.DB.GetTeachingAssignment(r.Context(), asid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(assignment)

}

func (h *Apiconfig) GetTeachingAssignmentsByTeacher(w http.ResponseWriter, r *http.Request) {
	teacherId := r.PathValue("teacher_id")
	tid, err := uuid.Parse(teacherId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	teachingAssignment, err := h.DB.GetTeachingAssignmentsByTeacher(r.Context(), tid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teachingAssignment)
}

func (h *Apiconfig) GetTeachingAssignmentsByClass(w http.ResponseWriter, r *http.Request) {
	classId := r.PathValue("class_id")
	classid, err := uuid.Parse(classId)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	classAssignment, err := h.DB.GetTeachingAssignmentsByClass(r.Context(), classid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(classAssignment)
}

func (h *Apiconfig) DeleteTeachingAssignment(w http.ResponseWriter, r *http.Request) {
	tassignment := r.PathValue("assignment_id")
	teachingAssignment, err := uuid.Parse(tassignment)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	err = h.DB.DeleteTeachingAssignment(r.Context(), teachingAssignment)
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			http.Error(w, "cannot remove this teaching assignment because it has recorded marks", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusNoContent)
}
